package pipeline

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"demo/internal/pipeline/interfaces"

	"github.com/openai/openai-go"
	"github.com/samber/lo"
	"github.com/sourcegraph/conc"
)

type Pipeline struct {
	reqID   string
	ctx     context.Context    // 请求级 Context
	connCtx *ConnectionContext // 连接级 Context

	// AI 客户端（从 ConnectionContext 获取，连接级单例）
	asrClient interfaces.ASRClient
	llmClient interfaces.LLMClient
	ttsClient interfaces.TTSClient
	vlmClient interfaces.VLMClient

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
	Context           context.Context
	ConnectionContext *ConnectionContext
	Logger            *slog.Logger
	ReqID             string
}

func NewPipeline(params NewPipelineParams) (*Pipeline, error) {
	return &Pipeline{
		reqID:     params.ReqID,
		ctx:       params.Context,
		connCtx:   params.ConnectionContext,
		asrClient: params.ConnectionContext.GetASR(),
		llmClient: params.ConnectionContext.GetLLM(),
		ttsClient: params.ConnectionContext.GetTTS(),
		vlmClient: params.ConnectionContext.GetVLM(),
		logger:    params.Logger.With(slog.String("req_id", params.ReqID)),
	}, nil
}

func (p *Pipeline) StartWithAudio(inputAudioUrl string, imageUrl string, pipelineResponseChan chan<- PipelineResponse) {

	defer close(pipelineResponseChan)

	ttsReadyChan := make(chan bool)
	ttsResponseChan := make(chan interfaces.TTSResponse)

	go p.ttsClient.Connect(ttsResponseChan, ttsReadyChan)

	// ⚠️ 使用 ConnectionContext 而不是 Pipeline Context
	// 这样即使 Pipeline 结束了，VLM 也能继续运行完成
	if !lo.IsNil(p.vlmClient) && imageUrl != "" {
		go p.startVLMAsync(imageUrl)
	}

	startTime := time.Now()
	asrResult, err := p.asrClient.SendAudio(p.connCtx.Context(), p.connCtx.GetConnID(), inputAudioUrl)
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
		p.connCtx.Context(),
		"ASR completed",
		slog.String("req_id", p.reqID),
		slog.String("result", asrResult),
		slog.Int64("duration_ms", duration.Milliseconds()),
	)

	select {
	case <-p.connCtx.Context().Done():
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

func (p *Pipeline) consumeLLMResponse(
	llmResponseChan <-chan interfaces.LLMResponse,
	pipelineResponseChan chan<- PipelineResponse,
	ttsReadyChan <-chan bool,
) {
	defer func() {
		if err := p.ttsClient.Finish(); err != nil {
			p.logger.ErrorContext(p.connCtx.Context(), "Failed to finish TTS",
				slog.String("error", err.Error()))
		}
	}()

	// 等待 TTS 连接就绪
	p.logger.InfoContext(p.connCtx.Context(), "等待 TTS 连接...")
	<-ttsReadyChan
	p.logger.InfoContext(p.connCtx.Context(), "TTS 连接成功")

	haveResponse := false
	fullResponse := ""
	llmStartTime := time.Now()

	for {
		select {
		case <-p.ctx.Done():
			return
		case llmResponse, ok := <-llmResponseChan:
			if !ok {
				p.logger.InfoContext(p.connCtx.Context(), "LLM response completed",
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
				p.logger.InfoContext(p.connCtx.Context(), "LLM first token received",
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

	for {
		select {
		case <-p.ctx.Done():
			return
		case ttsResponse, ok := <-ttsResponseChan:
			if !ok {
				return
			}

			if ttsResponse.Error != nil {
				pipelineResponseChan <- PipelineResponse{
					ReqID: p.reqID,
					Error: ttsResponse.Error,
				}
				p.logger.ErrorContext(p.connCtx.Context(), "TTS error",
					slog.String("error", ttsResponse.Error.Error()))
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
			p.logger.WarnContext(p.ctx, "VLM panic recovered",
				slog.Any("error", r))
		}
	}()

	if lo.IsNil(p.vlmClient) {
		return
	}

	// 使用连接级 Context（而非请求级），让 VLM 能跑完
	vlmCtx := p.connCtx.Context()

	p.vlmClient.Init(interfaces.VLMClientParams{
		ReqCtx: vlmCtx,
		ReqID:  p.reqID,
		Prompt: "用一句话描述用户表情、形象/穿着、肢体语言和周遭环境",
	})

	startTime := time.Now()
	response, err := p.vlmClient.AnalyzeImage(imageUrl)
	duration := time.Since(startTime)

	if err != nil {
		p.logger.WarnContext(vlmCtx, "VLM analysis failed",
			slog.String("error", err.Error()),
			slog.Int64("duration_ms", duration.Milliseconds()))
		return
	}

	// 清理之前的 Vision 上下文
	p.cleanupPreviousVisionMessages()

	// 将 VLM 结果作为 AssistantMessage 注入对话历史
	p.addVLMContextToHistory(response.Description)

	p.logger.InfoContext(vlmCtx, "VLM result appended to messages",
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

	p.logger.InfoContext(p.connCtx.Context(),
		"Adding VLM context as AssistantMessage",
		slog.String("context", contextMessage))

	// 将 VLM 描述伪装成 AI 的观察结果
	assistantMessage := openai.AssistantMessage(contextMessage)
	p.llmClient.AppendMessages([]openai.ChatCompletionMessageParamUnion{assistantMessage})
}
