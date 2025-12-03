package pipeline

import (
	"context"
	"fmt"
	"log/slog"

	"demo/internal/pipeline/interfaces"
	"demo/pkg/errors"
)

// Pipeline 执行 ASR → LLM → TTS 流程
// 参考 backend-ng 的 Pipeline Mode 设计
type Pipeline struct {
	connCtx *ConnectionContext
	logger  *slog.Logger
	reqID   string
}

// NewPipeline 创建 Pipeline 实例
func NewPipeline(connCtx *ConnectionContext, reqID string) *Pipeline {
	return &Pipeline{
		connCtx: connCtx,
		logger:  connCtx.GetLogger().With(slog.String("req_id", reqID)),
		reqID:   reqID,
	}
}

// ProcessAudio 处理音频输入，执行完整的 ASR → LLM → TTS 流程
// 返回音频响应 channel
func (p *Pipeline) ProcessAudio(ctx context.Context, audioData []byte) (<-chan []byte, error) {
	p.logger.Info("Pipeline processing started", slog.Int("audio_size", len(audioData)))

	// 步骤 1: ASR - 音频转文本
	text, err := p.performASR(ctx, audioData)
	if err != nil {
		return nil, errors.Wrap(err, errors.ErrASRFailed.Code, "ASR processing failed")
	}

	p.logger.Info("ASR completed", slog.String("text", text))

	// 步骤 2: LLM → TTS 流式处理
	audioChan, err := p.performLLMAndTTS(ctx, text)
	if err != nil {
		return nil, err
	}

	return audioChan, nil
}

// performASR 执行语音识别
func (p *Pipeline) performASR(ctx context.Context, audioData []byte) (string, error) {
	asr := p.connCtx.GetASR()
	if asr == nil {
		return "", fmt.Errorf("ASR client not initialized")
	}

	// 初始化 ASR client
	asr.Init(interfaces.ASRClientParams{
		ReqCtx: ctx,
		ReqID:  p.reqID,
	})

	// 调用 ASR
	text, err := asr.SendAudio(audioData)
	if err != nil {
		p.logger.Error("ASR failed", slog.String("error", err.Error()))
		return "", err
	}

	return text, nil
}

// performLLMAndTTS 执行 LLM → TTS 流式处理
func (p *Pipeline) performLLMAndTTS(ctx context.Context, userInput string) (<-chan []byte, error) {
	llm := p.connCtx.GetLLM()
	tts := p.connCtx.GetTTS()

	if llm == nil {
		return nil, fmt.Errorf("LLM client not initialized")
	}
	if tts == nil {
		return nil, fmt.Errorf("TTS client not initialized")
	}

	// 初始化 TTS client
	tts.Init(interfaces.TTSClientParams{
		Ctx:   ctx,
		ReqID: p.reqID,
	})

	// 创建 TTS 响应 channel
	ttsResponseChan := make(chan interfaces.TTSResponse, 10)
	ttsReady := make(chan bool)

	// 启动 TTS 连接
	tts.Connect(ttsResponseChan, ttsReady)

	// 等待 TTS 就绪
	select {
	case <-ttsReady:
		p.logger.Debug("TTS connection ready")
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// 创建 LLM 响应 channel
	llmResponseChan := make(chan interfaces.LLMResponse, 10)

	// 发送 LLM 请求
	llm.SendMessage(interfaces.Message{
		Role:    "user",
		Content: userInput,
	}, llmResponseChan)

	// 创建最终的音频输出 channel
	audioChan := make(chan []byte, 20)

	// 启动 goroutine 处理 LLM → TTS 流
	go p.streamLLMToTTS(ctx, llmResponseChan, tts, ttsResponseChan, audioChan)

	return audioChan, nil
}

// streamLLMToTTS 将 LLM 流式输出传递给 TTS，并输出音频
func (p *Pipeline) streamLLMToTTS(
	ctx context.Context,
	llmResponseChan <-chan interfaces.LLMResponse,
	tts interfaces.TTSClient,
	ttsResponseChan <-chan interfaces.TTSResponse,
	audioChan chan<- []byte,
) {
	defer close(audioChan)

	// Goroutine 1: 消费 LLM 响应并发送给 TTS
	llmDone := make(chan bool)
	go func() {
		defer close(llmDone)

		for {
			select {
			case <-ctx.Done():
				return
			case resp, ok := <-llmResponseChan:
				if !ok {
					// LLM channel 关闭
					tts.Finish()
					return
				}

				if resp.Error != nil {
					p.logger.Error("LLM error", slog.String("error", resp.Error.Error()))
					tts.Finish()
					return
				}

				// 发送文本给 TTS（增量）
				if resp.Type == interfaces.LLMResponseTypeDelta && resp.Message != "" {
					if err := tts.SendText(resp.Message); err != nil {
						p.logger.Error("TTS SendText failed", slog.String("error", err.Error()))
						return
					}
				}

				// LLM 完成
				if resp.Type == interfaces.LLMResponseTypeComplete {
					p.logger.Debug("LLM generation completed")
					tts.Finish()
					return
				}
			}
		}
	}()

	// Goroutine 2: 消费 TTS 音频输出
	for {
		select {
		case <-ctx.Done():
			return
		case resp, ok := <-ttsResponseChan:
			if !ok {
				// TTS channel 关闭
				return
			}

			if resp.Error != nil {
				p.logger.Error("TTS error", slog.String("error", resp.Error.Error()))
				return
			}

			// 发送音频数据
			if len(resp.Audio) > 0 {
				select {
				case audioChan <- resp.Audio:
				case <-ctx.Done():
					return
				}
			}

			// TTS 完成
			if resp.IsLast {
				p.logger.Debug("TTS generation completed")
				return
			}
		}
	}
}

// AnalyzeImageAsync 异步处理图像（VLM）
func (p *Pipeline) AnalyzeImageAsync(ctx context.Context, imageData []byte) {
	vlm := p.connCtx.GetVLM()
	if vlm == nil {
		p.logger.Warn("VLM client not initialized, skipping image analysis")
		return
	}

	go func() {
		// 初始化 VLM client
		vlm.Init(ctx, interfaces.VLMClientParams{
			ReqID:  p.reqID,
			Prompt: "请描述图像中的内容、场景和物体",
		})

		// 分析图像
		result, err := vlm.AnalyzeImage(ctx, imageData)
		if err != nil {
			p.logger.Error("VLM analysis failed", slog.String("error", err.Error()))
			return
		}

		if result.Error != nil {
			p.logger.Error("VLM result error", slog.String("error", result.Error.Error()))
			return
		}

		p.logger.Info("VLM analysis completed", slog.String("description", result.Description))

		// 将视觉信息注入到 LLM 上下文
		llm := p.connCtx.GetLLM()
		if llm != nil {
			llm.AppendMessages([]interfaces.Message{
				{
					Role:    "system",
					Content: fmt.Sprintf("视觉信息: %s", result.Description),
				},
			})
		}
	}()
}

// HandleInterrupt 处理中断逻辑
func (p *Pipeline) HandleInterrupt() {
	p.logger.Info("Pipeline interrupted")
	p.connCtx.Cancel()
}
