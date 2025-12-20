package conversation

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"demo/internal/biz/domain/dialogue"
	"demo/internal/infra/ai"
	"demo/internal/infra/ai/interfaces"

	"github.com/openai/openai-go"
	"github.com/samber/lo"
	"github.com/sourcegraph/conc"
)

// ConversationEngine 对话引擎（基础设施层技术组件）
// 职责：
// 1. 处理 ASR → LLM → TTS 技术流程
// 2. 管理 goroutines 和 channels
// 3. 处理 AI 客户端流式响应
// 4. 音频重采样等技术细节
type ConversationEngine struct {
	aiClientFactory *ai.Factory
	logger          *slog.Logger
}

// NewConversationEngine 创建对话引擎
func NewConversationEngine(
	aiClientFactory *ai.Factory,
	logger *slog.Logger,
) *ConversationEngine {
	return &ConversationEngine{
		aiClientFactory: aiClientFactory,
		logger:          logger,
	}
}

// GetAIFactory 获取 AI 客户端工厂（供 ConversationUsecase 使用）
func (e *ConversationEngine) GetAIFactory() *ai.Factory {
	return e.aiClientFactory
}

// TurnProcessingParams 处理单次 Turn 的参数
type TurnProcessingParams struct {
	Ctx          context.Context       // 请求级 Context
	ConnCtx      context.Context       // 连接级 Context（用于 VLM）
	Turn         dialogue.ITurnContext // ✅ 使用接口
	SystemPrompt string
	Messages     []openai.ChatCompletionMessageParamUnion // 对话历史
	VLMPrompt    string                                   // ✅ VLM 提示词（由应用层传入）
}

// TurnResponse 对话响应（统一响应类型）
type TurnResponse struct {
	ReqID        string
	ResponseType ResponseType

	// 流式数据（实时发送）
	Text  string // LLM 流式文本片段
	Audio []byte // TTS 流式音频片段

	// 完整结果（处理完成后发送）
	ASRResult   string // ✅ ASR 完整识别结果
	LLMComplete string // ✅ LLM 完整响应
	VLMResult   string // ✅ VLM 分析结果
	TTSComplete []byte // ✅ TTS 完整音频

	IsLast bool
	Error  error
}

// ResponseType 响应类型
type ResponseType string

const (
	ResponseTypeText      ResponseType = "text"      // LLM 生成的文本
	ResponseTypeAudio     ResponseType = "audio"     // TTS 生成的音频
	ResponseTypeASRResult ResponseType = "asrresult" // ASR 识别结果
)

// ProcessTurn 处理单次 Turn（核心方法）
// 编排：ASR → LLM → TTS 流程
// 使用 SessionContext 的连接级 AI 客户端（资源复用）
func (e *ConversationEngine) ProcessTurn(
	params TurnProcessingParams,
	sessionCtx *SessionContext,
) (<-chan TurnResponse, error) {
	ctx := params.Ctx
	turn := params.Turn
	reqID := turn.ID().String()
	logger := e.logger.With(slog.String("req_id", reqID))

	responseChan := make(chan TurnResponse, 10)

	// 1. 使用 SessionContext 的 AI 客户端（连接级复用）
	asrClient, llmClient, ttsClient, vlmClient := sessionCtx.GetAIClients()

	// 2. 异步处理（使用 SessionContext 的 WaitGroup）
	sessionCtx.WaitGroupAdd()
	go func() {
		defer sessionCtx.WaitGroupDone()
		defer close(responseChan)

		// 处理音频输入（ASR → LLM → TTS）
		if turn.AudioURL() != "" {
			e.processAudioInput(ctx, params.ConnCtx, turn, asrClient, llmClient, ttsClient, vlmClient, params.Messages, params.VLMPrompt, responseChan, logger)
		} else {
			// 处理文本输入（跳过 ASR）
			e.processTextInput(ctx, params.ConnCtx, turn, llmClient, ttsClient, vlmClient, params.Messages, params.VLMPrompt, responseChan, logger)
		}
	}()

	return responseChan, nil
}

// processAudioInput 处理音频输入（ASR → LLM → TTS）
func (e *ConversationEngine) processAudioInput(
	ctx, connCtx context.Context,
	turn dialogue.ITurnContext,
	asrClient interfaces.ASRClient,
	llmClient interfaces.LLMClient,
	ttsClient interfaces.TTSClient,
	vlmClient interfaces.VLMClient,
	conversationMessages []openai.ChatCompletionMessageParamUnion,
	vlmPrompt string,
	responseChan chan<- TurnResponse,
	logger *slog.Logger,
) {
	reqID := turn.ID().String()
	logger.InfoContext(ctx, "Starting audio processing")

	// 1. 启动 TTS 连接
	ttsReadyChan := make(chan bool)
	ttsResponseChan := make(chan interfaces.TTSResponse)
	go ttsClient.Connect(ttsResponseChan, ttsReadyChan)

	// 2. 启动 VLM 异步分析（如果有图像）
	if !lo.IsNil(vlmClient) && turn.ImageURL() != "" {
		go e.analyzeImageAsync(
			connCtx,
			vlmClient,
			turn.ImageURL(),
			vlmPrompt,    // ✅ 使用参数传入的提示词
			responseChan, // ✅ 通过 channel 返回结果
			reqID,
			logger,
		)
	}

	// 3. ASR 识别
	startTime := time.Now()
	asrResult, err := asrClient.SendAudio(ctx, reqID, turn.AudioURL())
	if err != nil {
		responseChan <- TurnResponse{
			ReqID: reqID,
			Error: err,
		}
		return
	}

	duration := time.Since(startTime)
	logger.InfoContext(ctx, "ASR completed",
		slog.String("result", asrResult),
		slog.Int64("duration_ms", duration.Milliseconds()))

	// 发送 ASR 结果
	responseChan <- TurnResponse{
		ReqID:        reqID,
		ResponseType: ResponseTypeASRResult,
		Text:         asrResult,
		ASRResult:    asrResult, // ✅ 返回完整结果
	}

	// 检查 context 是否被取消
	select {
	case <-ctx.Done():
		return
	default:
	}

	// 4. LLM 生成（使用完整对话历史 + 当前用户消息）
	userMessage := openai.UserMessage(asrResult)
	fullMessages := append(conversationMessages, userMessage)

	logger.InfoContext(ctx, "Calling LLM",
		slog.Int("message_count", len(fullMessages)))

	llmResponseChan := make(chan interfaces.LLMResponse)
	go llmClient.CreateChatCompletion(ctx, fullMessages, llmResponseChan)

	// 5. 并发处理 LLM 和 TTS 响应
	var wg conc.WaitGroup
	wg.Go(func() {
		e.consumeLLMResponse(ctx, llmResponseChan, ttsClient, ttsReadyChan, responseChan, reqID, logger)
	})
	wg.Go(func() {
		e.consumeTTSResponse(ctx, ttsResponseChan, responseChan, reqID, logger)
	})

	wg.Wait()
}

// processTextInput 处理文本输入（跳过 ASR）
func (e *ConversationEngine) processTextInput(
	ctx, connCtx context.Context,
	turn dialogue.ITurnContext,
	llmClient interfaces.LLMClient,
	ttsClient interfaces.TTSClient,
	vlmClient interfaces.VLMClient,
	conversationMessages []openai.ChatCompletionMessageParamUnion,
	vlmPrompt string,
	responseChan chan<- TurnResponse,
	logger *slog.Logger,
) {
	reqID := turn.ID().String()
	logger.InfoContext(ctx, "Starting text processing")

	// 1. 启动 TTS 连接
	ttsReadyChan := make(chan bool)
	ttsResponseChan := make(chan interfaces.TTSResponse)
	go ttsClient.Connect(ttsResponseChan, ttsReadyChan)

	// 2. 启动 VLM（如果有图像）
	if !lo.IsNil(vlmClient) && turn.ImageURL() != "" {
		go e.analyzeImageAsync(
			connCtx,
			vlmClient,
			turn.ImageURL(),
			vlmPrompt, // ✅ 使用参数
			responseChan,
			reqID,
			logger,
		)
	}

	// 检查 context 是否被取消
	select {
	case <-ctx.Done():
		return
	default:
	}

	// 3. LLM 生成（使用完整对话历史 + 当前用户消息）
	userMessage := openai.UserMessage(turn.UserInput())
	fullMessages := append(conversationMessages, userMessage)

	logger.InfoContext(ctx, "Calling LLM",
		slog.Int("message_count", len(fullMessages)))

	llmResponseChan := make(chan interfaces.LLMResponse)
	go llmClient.CreateChatCompletion(ctx, fullMessages, llmResponseChan)

	// 4. 并发处理 LLM 和 TTS 响应
	var wg conc.WaitGroup
	wg.Go(func() {
		e.consumeLLMResponse(ctx, llmResponseChan, ttsClient, ttsReadyChan, responseChan, reqID, logger)
	})
	wg.Go(func() {
		e.consumeTTSResponse(ctx, ttsResponseChan, responseChan, reqID, logger)
	})

	wg.Wait()
}

// consumeLLMResponse 消费 LLM 响应流（私有方法）
func (e *ConversationEngine) consumeLLMResponse(
	ctx context.Context,
	llmResponseChan <-chan interfaces.LLMResponse,
	ttsClient interfaces.TTSClient,
	ttsReadyChan <-chan bool,
	responseChan chan<- TurnResponse,
	reqID string,
	logger *slog.Logger,
) {
	defer func() {
		if err := ttsClient.Finish(); err != nil {
			logger.ErrorContext(ctx, "Failed to finish TTS",
				slog.String("error", err.Error()))
		}
	}()

	// 等待 TTS 就绪（带超时，避免无限等待）
	logger.InfoContext(ctx, "等待 TTS 连接...")
	ttsReady := false
	select {
	case <-ctx.Done():
		logger.WarnContext(ctx, "Context cancelled while waiting for TTS")
		return
	case <-ttsReadyChan:
		logger.InfoContext(ctx, "TTS 连接成功")
		ttsReady = true
	}

	haveResponse := false
	fullResponse := ""
	llmStartTime := time.Now()

	for {
		select {
		case <-ctx.Done():
			return
		case llmResponse, ok := <-llmResponseChan:
			if !ok {
				logger.InfoContext(ctx, "LLM response completed",
					slog.String("full_response", fullResponse))

				// ✅ 发送完整响应
				responseChan <- TurnResponse{
					ReqID:       reqID,
					LLMComplete: fullResponse, // ✅ 返回完整结果
				}
				return
			}

			if llmResponse.Error != nil {
				responseChan <- TurnResponse{
					ReqID: reqID,
					Error: llmResponse.Error,
				}
				return
			}

			// 记录首 Token 延迟
			if !haveResponse {
				haveResponse = true
				logger.InfoContext(ctx, "LLM first token received",
					slog.Int64("delay_ms", time.Since(llmStartTime).Milliseconds()))
			}

			fullResponse += llmResponse.Message

			// 流式送入 TTS（如果 TTS 已就绪）
			// ✅ 修复：TTS 失败不应该阻止 LLM 响应的传递
			if ttsReady {
				if err := ttsClient.SendText(llmResponse.Message); err != nil {
					logger.WarnContext(ctx, "Failed to send text to TTS, continuing without TTS",
						slog.String("error", err.Error()))
					// 记录错误但不阻止 LLM 响应
					ttsReady = false // 标记 TTS 不可用，后续不再尝试
				}
			}

			// 同步发送文本给前端（用于实时字幕）
			// ✅ 无论 TTS 是否成功，都要发送 LLM 文本
			responseChan <- TurnResponse{
				ReqID:        reqID,
				Text:         llmResponse.Message,
				ResponseType: ResponseTypeText,
			}
		}
	}
}

// consumeTTSResponse 消费 TTS 响应流（私有方法）
func (e *ConversationEngine) consumeTTSResponse(
	ctx context.Context,
	ttsResponseChan <-chan interfaces.TTSResponse,
	responseChan chan<- TurnResponse,
	reqID string,
	logger *slog.Logger,
) {
	hasNonEmptyAudio := false
	var allAudio []byte

	// 确保在所有退出路径发送 IsLast，让下游正确结束
	sendIsLast := func() {
		// ✅ 发送完整音频
		responseChan <- TurnResponse{
			ReqID:        reqID,
			ResponseType: ResponseTypeAudio,
			TTSComplete:  allAudio, // ✅ 返回完整音频
			IsLast:       true,
		}
	}

	for {
		select {
		case <-ctx.Done():
			sendIsLast()
			return
		case ttsResponse, ok := <-ttsResponseChan:
			if !ok {
				sendIsLast()
				return
			}

			if ttsResponse.Error != nil {
				responseChan <- TurnResponse{
					ReqID: reqID,
					Error: ttsResponse.Error,
				}
				logger.ErrorContext(ctx, "TTS error",
					slog.String("error", ttsResponse.Error.Error()))
				sendIsLast()
				return
			}

			if len(ttsResponse.Audio) > 0 {
				hasNonEmptyAudio = true
				allAudio = append(allAudio, ttsResponse.Audio...)
			}

			// 静默 TTS 检测（收到 IsLast 但无音频）
			if ttsResponse.IsLast && !hasNonEmptyAudio && len(ttsResponse.Audio) == 0 {
				responseChan <- TurnResponse{
					ReqID: reqID,
					Error: errors.New("silent TTS: no audio output"),
				}
				sendIsLast()
				return
			}

			responseChan <- TurnResponse{
				ReqID:        reqID,
				Audio:        ttsResponse.Audio,
				ResponseType: ResponseTypeAudio,
				IsLast:       ttsResponse.IsLast,
			}
		}
	}
}

// analyzeImageAsync VLM 异步分析（私有方法）
func (e *ConversationEngine) analyzeImageAsync(
	ctx context.Context,
	vlmClient interfaces.VLMClient,
	imageURL string,
	vlmPrompt string, // ✅ 由参数传入
	responseChan chan<- TurnResponse, // ✅ 通过 channel 返回
	reqID string,
	logger *slog.Logger,
) {
	logger.InfoContext(ctx, "Starting VLM analysis", slog.String("image_url", imageURL))

	startTime := time.Now()
	resp, err := vlmClient.AnalyzeImage(ctx, imageURL, vlmPrompt)
	duration := time.Since(startTime)

	if err != nil {
		logger.WarnContext(ctx, "VLM analysis failed",
			slog.String("error", err.Error()),
			slog.Int64("duration_ms", duration.Milliseconds()))
		return
	}

	// ✅ 通过 channel 返回结果
	responseChan <- TurnResponse{
		ReqID:     reqID,
		VLMResult: resp.Description, // ✅ 返回分析结果
	}

	logger.InfoContext(ctx, "VLM analysis completed",
		slog.String("description", resp.Description),
		slog.Int64("duration_ms", duration.Milliseconds()))
}
