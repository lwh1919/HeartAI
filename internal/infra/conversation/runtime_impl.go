package conversation

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"demo/internal/biz/ports"
	"demo/internal/infra/ai"
	"demo/internal/infra/ai/interfaces"

	"github.com/openai/openai-go"
	"github.com/samber/lo"
	"github.com/sourcegraph/conc"
)

// RuntimeImpl ConversationRuntime接口实现（基础层）
// 职责：技术执行（ASR→LLM→TTS Pipeline）
type RuntimeImpl struct {
	clientPool *ClientPool
	logger     *slog.Logger
}

// NewRuntimeImpl 创建Runtime实现
func NewRuntimeImpl(
	ctx context.Context,
	aiConfig AIConfigParams,
	aiFactory *ai.Factory,
	logger *slog.Logger,
) (*RuntimeImpl, error) {
	clientPool, err := NewClientPool(ctx, aiConfig, aiFactory, logger)
	if err != nil {
		return nil, err
	}

	return &RuntimeImpl{
		clientPool: clientPool,
		logger:     logger,
	}, nil
}

// ProcessSpeech 实现接口（技术执行）
func (r *RuntimeImpl) ProcessSpeech(
	ctx context.Context,
	req ports.ProcessSpeechRequest,
) (<-chan ports.RuntimeEvent, error) {
	eventChan := make(chan ports.RuntimeEvent, 15)

	// 获取AI客户端
	asrClient, llmClient, ttsClient, vlmClient := r.clientPool.GetAIClients()

	// 异步执行Pipeline（技术流程）
	r.clientPool.WaitGroupAdd()
	go func() {
		defer r.clientPool.WaitGroupDone()
		// 创建一个 WaitGroup 来等待所有异步操作
		var asyncOps sync.WaitGroup
		defer func() {
			asyncOps.Wait() // 等待所有异步操作完成
			close(eventChan)
		}()

		// Pipeline技术执行：ASR → LLM → TTS
		if req.AudioURL != "" {
			r.processAudioInput(
				ctx,
				req,
				asrClient,
				llmClient,
				ttsClient,
				vlmClient,
				eventChan,
				&asyncOps,
			)
		} else {
			// 处理文本输入（如打招呼，跳过ASR）
			r.processTextInput(
				ctx,
				req,
				llmClient,
				ttsClient,
				vlmClient,
				eventChan,
				&asyncOps,
			)
		}
	}()

	return eventChan, nil
}

// Close 实现接口（释放技术资源）
func (r *RuntimeImpl) Close() error {
	return r.clientPool.Close()
}

// processAudioInput 处理音频输入（ASR → LLM → TTS）
func (r *RuntimeImpl) processAudioInput(
	ctx context.Context,
	req ports.ProcessSpeechRequest,
	asrClient interfaces.ASRClient,
	llmClient interfaces.LLMClient,
	ttsClient interfaces.TTSClient,
	vlmClient interfaces.VLMClient,
	eventChan chan<- ports.RuntimeEvent,
	asyncOps *sync.WaitGroup,
) {
	logger := r.logger
	logger.InfoContext(ctx, "Starting audio processing")

	// 1. 启动 TTS 连接
	ttsReadyChan := make(chan bool)
	ttsResponseChan := make(chan interfaces.TTSResponse)
	go ttsClient.Connect(ttsResponseChan, ttsReadyChan)

	// 2. 启动 VLM 异步分析（如果有图像）
	if !lo.IsNil(vlmClient) && req.ImageURL != "" {
		asyncOps.Add(1) // 增加异步操作计数
		go func() {
			defer asyncOps.Done() // 完成时减少计数
			r.analyzeImageAsync(
				ctx,
				vlmClient,
				req.ImageURL,
				req.VLMPrompt,
				eventChan,
				logger,
			)
		}()
	}

	// 3. ASR 识别
	startTime := time.Now()
	asrResult, err := asrClient.SendAudio(ctx, "runtime-req", req.AudioURL)
	if err != nil {
		eventChan <- ports.RuntimeEvent{
			Type:  ports.RuntimeEventError,
			Error: err,
		}
		return
	}

	duration := time.Since(startTime)
	logger.InfoContext(ctx, "ASR completed",
		slog.String("result", asrResult),
		slog.Int64("duration_ms", duration.Milliseconds()))

	// 发送 ASR 结果
	eventChan <- ports.RuntimeEvent{
		Type:      ports.RuntimeEventASR,
		ASRResult: asrResult,
	}

	// 检查 context 是否被取消
	select {
	case <-ctx.Done():
		return
	default:
	}

	// 4. LLM 生成（使用完整对话历史 + 当前用户消息）
	userMessage := openai.UserMessage(asrResult)
	fullMessages := append(req.Messages, userMessage)

	logger.InfoContext(ctx, "Calling LLM",
		slog.Int("message_count", len(fullMessages)))

	llmResponseChan := make(chan interfaces.LLMResponse)
	go llmClient.CreateChatCompletion(ctx, fullMessages, llmResponseChan)

	// 5. 并发处理 LLM 和 TTS 响应
	var wg conc.WaitGroup
	wg.Go(func() {
		r.consumeLLMResponse(ctx, llmResponseChan, ttsClient, ttsReadyChan, eventChan, logger)
	})
	wg.Go(func() {
		r.consumeTTSResponse(ctx, ttsResponseChan, eventChan, logger)
	})

	wg.Wait()
}

// processTextInput 处理文本输入（跳过 ASR，用于打招呼等场景）
func (r *RuntimeImpl) processTextInput(
	ctx context.Context,
	req ports.ProcessSpeechRequest,
	llmClient interfaces.LLMClient,
	ttsClient interfaces.TTSClient,
	vlmClient interfaces.VLMClient,
	eventChan chan<- ports.RuntimeEvent,
	asyncOps *sync.WaitGroup,
) {
	logger := r.logger
	logger.InfoContext(ctx, "Starting text processing")

	// 1. 启动 TTS 连接
	ttsReadyChan := make(chan bool)
	ttsResponseChan := make(chan interfaces.TTSResponse)
	go ttsClient.Connect(ttsResponseChan, ttsReadyChan)

	// 2. 启动 VLM（如果有图像）
	if !lo.IsNil(vlmClient) && req.ImageURL != "" {
		asyncOps.Add(1) // 增加异步操作计数
		go func() {
			defer asyncOps.Done() // 完成时减少计数
			r.analyzeImageAsync(
				ctx,
				vlmClient,
				req.ImageURL,
				req.VLMPrompt,
				eventChan,
				logger,
			)
		}()
	}

	// 检查 context 是否被取消
	select {
	case <-ctx.Done():
		return
	default:
	}

	// 3. LLM 生成（直接使用Messages，用于文本输入场景）
	logger.InfoContext(ctx, "Calling LLM for text input",
		slog.Int("message_count", len(req.Messages)))

	llmResponseChan := make(chan interfaces.LLMResponse)
	go llmClient.CreateChatCompletion(ctx, req.Messages, llmResponseChan)

	// 4. 并发处理 LLM 和 TTS 响应
	var wg conc.WaitGroup
	wg.Go(func() {
		r.consumeLLMResponse(ctx, llmResponseChan, ttsClient, ttsReadyChan, eventChan, logger)
	})
	wg.Go(func() {
		r.consumeTTSResponse(ctx, ttsResponseChan, eventChan, logger)
	})

	wg.Wait()
}

// consumeLLMResponse 消费 LLM 响应流（私有方法）
func (r *RuntimeImpl) consumeLLMResponse(
	ctx context.Context,
	llmResponseChan <-chan interfaces.LLMResponse,
	ttsClient interfaces.TTSClient,
	ttsReadyChan <-chan bool,
	eventChan chan<- ports.RuntimeEvent,
	logger *slog.Logger,
) {
	defer func() {
		if err := ttsClient.Finish(); err != nil {
			logger.ErrorContext(ctx, "Failed to finish TTS",
				slog.String("error", err.Error()))
		}
	}()

	// 等待 TTS 就绪（带超时，避免无限等待）
	logger.InfoContext(ctx, "Waiting for TTS connection...")
	ttsReady := false
	select {
	case <-ctx.Done():
		logger.WarnContext(ctx, "Context cancelled while waiting for TTS")
		return
	case <-ttsReadyChan:
		logger.InfoContext(ctx, "TTS connected successfully")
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

				// 发送完整响应
				select {
				case eventChan <- ports.RuntimeEvent{
					Type:        ports.RuntimeEventLLM,
					LLMComplete: fullResponse,
				}:
				case <-ctx.Done():
					logger.InfoContext(ctx, "Context cancelled, skipping LLM complete event")
					return
				}
				return
			}

			if llmResponse.Error != nil {
				select {
				case eventChan <- ports.RuntimeEvent{
					Type:  ports.RuntimeEventError,
					Error: llmResponse.Error,
				}:
				case <-ctx.Done():
					logger.InfoContext(ctx, "Context cancelled, skipping LLM error event")
					return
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
			if ttsReady {
				if err := ttsClient.SendText(llmResponse.Message); err != nil {
					logger.WarnContext(ctx, "Failed to send text to TTS, continuing without TTS",
						slog.String("error", err.Error()))
					ttsReady = false // 标记 TTS 不可用，后续不再尝试
				}
			}

			// 同步发送文本给前端（用于实时字幕）
			select {
			case eventChan <- ports.RuntimeEvent{
				Type:     ports.RuntimeEventLLM,
				LLMChunk: llmResponse.Message,
			}:
			case <-ctx.Done():
				logger.InfoContext(ctx, "Context cancelled, skipping LLM chunk event")
				return
			}
		}
	}
}

// consumeTTSResponse 消费 TTS 响应流（私有方法）
func (r *RuntimeImpl) consumeTTSResponse(
	ctx context.Context,
	ttsResponseChan <-chan interfaces.TTSResponse,
	eventChan chan<- ports.RuntimeEvent,
	logger *slog.Logger,
) {
	hasNonEmptyAudio := false
	var allAudio []byte

	// 确保在所有退出路径发送 IsLast，让下游正确结束
	sendIsLast := func() {
		eventChan <- ports.RuntimeEvent{
			Type:        ports.RuntimeEventTTS,
			TTSComplete: allAudio,
			IsLast:      true,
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
				eventChan <- ports.RuntimeEvent{
					Type:  ports.RuntimeEventError,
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
				eventChan <- ports.RuntimeEvent{
					Type:  ports.RuntimeEventError,
					Error: errors.New("silent TTS: no audio output"),
				}
				sendIsLast()
				return
			}

			eventChan <- ports.RuntimeEvent{
				Type:     ports.RuntimeEventTTS,
				TTSChunk: ttsResponse.Audio,
				IsLast:   ttsResponse.IsLast,
			}

			// ✅ 如果已经发送了IsLast，立即返回，避免重复调用sendIsLast()⭐
			if ttsResponse.IsLast {
				return // 不再调用sendIsLast()，避免重复UpdateTurn
			}
		}
	}
}

// analyzeImageAsync VLM 异步分析（私有方法）
func (r *RuntimeImpl) analyzeImageAsync(
	ctx context.Context,
	vlmClient interfaces.VLMClient,
	imageURL string,
	vlmPrompt string,
	eventChan chan<- ports.RuntimeEvent,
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

	// 通过 channel 返回结果
	select {
	case eventChan <- ports.RuntimeEvent{
		Type:      ports.RuntimeEventVLM,
		VLMResult: resp.Description,
	}:
	case <-ctx.Done():
		// 上下文被取消，不发送事件
		logger.InfoContext(ctx, "Context cancelled, skipping VLM result")
	}

	logger.InfoContext(ctx, "VLM analysis completed",
		slog.String("description", resp.Description),
		slog.Int64("duration_ms", duration.Milliseconds()))
}
