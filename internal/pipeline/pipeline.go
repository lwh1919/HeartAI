package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"time"

	"demo/internal/config"
	"demo/internal/configkv"
	"demo/internal/pipeline/interfaces"

	"github.com/openai/openai-go"
	"github.com/samber/lo"
	"github.com/sourcegraph/conc"
)

type Pipeline struct {
	reqID   string
	ctx     context.Context // 请求级 Context
	connCtx context.Context // 连接级 Context（用于 VLM 等长时间操作）

	// AI 客户端（引用，不拥有）
	asrClient interfaces.ASRClient
	llmClient interfaces.LLMClient
	ttsClient interfaces.TTSClient
	vlmClient interfaces.VLMClient

	// 配置客户端（可选）
	configClient *configkv.Client

	// 音频验证器
	audioValidator *AudioValidator

	logger *slog.Logger
}

type PipelineResponseType string

const (
	PipelineResponseTypeAudio     PipelineResponseType = "audio"
	PipelineResponseTypeText      PipelineResponseType = "text"      // AI 生成的文本
	PipelineResponseTypeASRResult PipelineResponseType = "asrresult" // ASR 识别结果
)

type PipelineResponse struct {
	ReqID        string
	Audio        []byte
	Text         string
	ResponseType PipelineResponseType
	Error        error
	IsLast       bool // TTS 是否完成
}

type NewPipelineParams struct {
	Context           context.Context // Request-level context
	ConnectionContext context.Context // Connection-level context (for VLM)
	ReqID             string
	ASRClient         interfaces.ASRClient
	LLMClient         interfaces.LLMClient
	TTSClient         interfaces.TTSClient
	VLMClient         interfaces.VLMClient
	ConfigClient      *configkv.Client // 配置客户端（可选）
	Logger            *slog.Logger
}

func NewPipeline(params NewPipelineParams) (*Pipeline, error) {
	connCtx := params.ConnectionContext
	logger := params.Logger.With(slog.String("req_id", params.ReqID))
	return &Pipeline{
		reqID:          params.ReqID,
		ctx:            params.Context,
		connCtx:        connCtx,
		asrClient:      params.ASRClient,
		llmClient:      params.LLMClient,
		ttsClient:      params.TTSClient,
		vlmClient:      params.VLMClient,
		configClient:   params.ConfigClient,
		audioValidator: NewAudioValidator(logger), // 初始化音频验证器
		logger:         logger,
	}, nil
}

func (p *Pipeline) StartWithAudio(inputAudioUrl string, imageUrl string, pipelineResponseChan chan<- PipelineResponse) {
	// 注意：channel 由 Processor 负责关闭，这里不要 close

	// ✅ 1. 验证音频文件（在编排层统一处理）
	if err := p.audioValidator.ValidateAudioURL(p.ctx, p.reqID, inputAudioUrl); err != nil {
		p.logger.WarnContext(p.ctx, "音频文件验证失败",
			slog.String("audio_url", inputAudioUrl),
			slog.String("error", err.Error()))
		pipelineResponseChan <- PipelineResponse{
			ReqID: p.reqID,
			Error: fmt.Errorf("音频文件验证失败: %w", err),
		}
		return
	}

	ttsReadyChan := make(chan bool)
	ttsResponseChan := make(chan interfaces.TTSResponse)

	go p.ttsClient.Connect(ttsResponseChan, ttsReadyChan)

	// 启动 VLM 异步分析（使用连接级 Context）
	if !lo.IsNil(p.vlmClient) && imageUrl != "" {
		go p.startVLMAsync(imageUrl)
	}

	startTime := time.Now()
	asrResult, err := p.asrClient.SendAudio(p.ctx, p.reqID, inputAudioUrl)
	if err != nil {
		pipelineResponseChan <- PipelineResponse{
			ReqID: p.reqID,
			Error: err,
		}
		return
	}

	pipelineResponseChan <- PipelineResponse{
		ReqID:        p.reqID,
		ResponseType: PipelineResponseTypeASRResult,
		Text:         asrResult,
	}

	duration := time.Since(startTime)
	//TODO: 引入gokit包装模式的中间件
	p.logger.InfoContext(
		p.ctx,
		"ASR completed",
		slog.String("req_id", p.reqID),
		slog.String("result", asrResult),
		slog.Int64("duration_ms", duration.Milliseconds()),
	)

	select {
	case <-p.ctx.Done():
		return
	default:
	}

	userMessage := openai.UserMessage(asrResult)
	llmResponseChan := make(chan interfaces.LLMResponse)
	p.llmClient.SendMessage(userMessage, llmResponseChan)

	var wg conc.WaitGroup
	wg.Go(func() {
		p.consumeLLMResponse(llmResponseChan, pipelineResponseChan, ttsReadyChan)
	})
	wg.Go(func() {
		p.consumeTTSResponse(ttsResponseChan, pipelineResponseChan)
	})

	wg.Wait()
}

// StartWithText 从文本输入开始 Pipeline（跳过 ASR）
func (p *Pipeline) StartWithText(message openai.ChatCompletionMessageParamUnion, imageUrl string, pipelineResponseChan chan<- PipelineResponse) {
	// 注意：channel 由 Processor 负责关闭，这里不要 close

	ttsReadyChan := make(chan bool)
	ttsResponseChan := make(chan interfaces.TTSResponse)

	go p.ttsClient.Connect(ttsResponseChan, ttsReadyChan)

	// 启动 VLM（如果有图像）
	if !lo.IsNil(p.vlmClient) && imageUrl != "" {
		go p.startVLMAsync(imageUrl)
	}

	select {
	case <-p.ctx.Done():
		return
	default:
	}

	llmResponseChan := make(chan interfaces.LLMResponse)
	p.llmClient.SendMessage(message, llmResponseChan)

	var wg conc.WaitGroup
	wg.Go(func() {
		p.consumeLLMResponse(llmResponseChan, pipelineResponseChan, ttsReadyChan)
	})
	wg.Go(func() {
		p.consumeTTSResponse(ttsResponseChan, pipelineResponseChan)
	})

	wg.Wait()
}

func (p *Pipeline) consumeLLMResponse(
	llmResponseChan <-chan interfaces.LLMResponse,
	pipelineResponseChan chan<- PipelineResponse,
	ttsReadyChan <-chan bool,
) {
	defer func() {
		if err := p.ttsClient.Finish(); err != nil {
			p.logger.ErrorContext(p.ctx, "Failed to finish TTS",
				slog.String("error", err.Error()))
		}
	}()

	// 等待 TTS 连接就绪（同时检查 context 取消）
	p.logger.InfoContext(p.ctx, "等待 TTS 连接...")
	select {
	case <-p.ctx.Done():
		p.logger.WarnContext(p.ctx, "Context cancelled while waiting for TTS")
		return
	case <-ttsReadyChan:
		p.logger.InfoContext(p.ctx, "TTS 连接成功")
	}

	haveResponse := false
	fullResponse := ""
	llmStartTime := time.Now()

	for {
		select {
		case <-p.ctx.Done():
			return
		case llmResponse, ok := <-llmResponseChan:
			if !ok {
				p.logger.InfoContext(p.ctx, "LLM response completed",
					slog.String("full_response", fullResponse))
				return
			}

			if llmResponse.Error != nil {
				pipelineResponseChan <- PipelineResponse{
					ReqID: p.reqID,
					Error: llmResponse.Error,
				}
				return
			}

			// 记录首 Token 延迟
			if !haveResponse {
				haveResponse = true
				p.logger.InfoContext(p.ctx, "LLM first token received",
					slog.Int64("delay_ms", time.Since(llmStartTime).Milliseconds()))
			}

			fullResponse += llmResponse.Message

			// 流式送入 TTS
			if err := p.ttsClient.SendText(llmResponse.Message); err != nil {
				pipelineResponseChan <- PipelineResponse{
					ReqID: p.reqID,
					Error: err,
				}
				return
			}

			// 同步发送文本给前端（用于实时字幕）
			pipelineResponseChan <- PipelineResponse{
				ReqID:        p.reqID,
				Text:         llmResponse.Message,
				ResponseType: PipelineResponseTypeText,
			}
		}
	}
}

func (p *Pipeline) consumeTTSResponse(
	ttsResponseChan <-chan interfaces.TTSResponse,
	pipelineResponseChan chan<- PipelineResponse,
) {
	hasNonEmptyAudio := false

	// 确保在所有退出路径发送 IsLast，让下游正确结束
	sendIsLast := func() {
		pipelineResponseChan <- PipelineResponse{
			ReqID:        p.reqID,
			ResponseType: PipelineResponseTypeAudio,
			IsLast:       true,
		}
	}

	for {
		select {
		case <-p.ctx.Done():
			sendIsLast()
			return
		case ttsResponse, ok := <-ttsResponseChan:
			if !ok {
				sendIsLast()
				return
			}

			if ttsResponse.Error != nil {
				pipelineResponseChan <- PipelineResponse{
					ReqID: p.reqID,
					Error: ttsResponse.Error,
				}
				p.logger.ErrorContext(p.ctx, "TTS error",
					slog.String("error", ttsResponse.Error.Error()))
				sendIsLast()
				return
			}

			if len(ttsResponse.Audio) > 0 {
				hasNonEmptyAudio = true
			}

			// 静默 TTS 检测（收到 IsLast 但无音频）
			if ttsResponse.IsLast && !hasNonEmptyAudio && len(ttsResponse.Audio) == 0 {
				pipelineResponseChan <- PipelineResponse{
					ReqID: p.reqID,
					Error: errors.New("silent TTS: no audio output"),
				}
				sendIsLast()
				return
			}

			pipelineResponseChan <- PipelineResponse{
				ReqID:        p.reqID,
				Audio:        ttsResponse.Audio,
				ResponseType: PipelineResponseTypeAudio,
				IsLast:       ttsResponse.IsLast,
			}
		}
	}
}

func (p *Pipeline) startVLMAsync(imageUrl string) {
	defer func() {
		if r := recover(); r != nil {
			p.logger.ErrorContext(p.ctx, "VLM panic recovered",
				slog.Any("panic", r),
				slog.String("stack", string(debug.Stack())),
				slog.String("req_id", p.reqID))
		}
	}()

	if lo.IsNil(p.vlmClient) {
		return
	}

	// 从 ConfigKV 获取 VLM 提示词，如果没有配置则使用默认值
	vlmPrompt := config.DefaultVLMPrompt
	if p.configClient != nil {
		vlmPrompt = p.configClient.FetchVLMPrompt(p.connCtx)
	}

	// ✅ 使用连接级 Context，允许 VLM 在请求被打断后继续完成
	// 参考 backend-ng: VLM 分析通常需要 3-5 秒，不应该被用户打断中止
	// VLM 结果会被添加到 LLM 的对话历史中，后续请求仍然可以使用
	p.vlmClient.Init(interfaces.VLMClientParams{
		ReqCtx: p.connCtx, // 使用连接级 Context
		ReqID:  p.reqID,
		Prompt: vlmPrompt,
	})

	startTime := time.Now()
	response, err := p.vlmClient.AnalyzeImage(imageUrl)
	duration := time.Since(startTime)

	if err != nil {
		p.logger.WarnContext(p.ctx, "VLM analysis failed",
			slog.String("error", err.Error()),
			slog.Int64("duration_ms", duration.Milliseconds()))
		return
	}

	// 清理之前的 Vision 上下文
	p.cleanupPreviousVisionMessages()

	// 将 VLM 结果作为 AssistantMessage 注入对话历史
	p.addVLMContextToHistory(response.Description)

	p.logger.InfoContext(p.ctx, "VLM result appended to messages",
		slog.String("description", response.Description),
		slog.Int64("duration_ms", duration.Milliseconds()))
}

const visionPrefix = "[Vision] "

func (p *Pipeline) cleanupPreviousVisionMessages() {
	p.llmClient.FilterMessages(func(message openai.ChatCompletionMessageParamUnion, index int) bool {
		// 移除之前的 Vision 描述（避免重复）
		if message.OfAssistant != nil {
			// 检查 Content 是否为字符串类型
			if strings.HasPrefix(message.OfAssistant.Content.OfString.Value, visionPrefix) {
				return false
			}
		}
		return true // 保留
	})
}

func (p *Pipeline) addVLMContextToHistory(vlmDescription string) {
	contextMessage := visionPrefix + vlmDescription

	p.logger.InfoContext(p.ctx,
		"Adding VLM context as AssistantMessage",
		slog.String("context", contextMessage))

	// 将 VLM 描述伪装成 AI 的观察结果
	assistantMessage := openai.AssistantMessage(contextMessage)
	p.llmClient.AppendMessages([]openai.ChatCompletionMessageParamUnion{assistantMessage})
}
