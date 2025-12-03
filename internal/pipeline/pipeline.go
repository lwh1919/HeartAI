package pipeline

import (
	"context"
	"fmt"
	"log/slog"

	"demo/pkg/errors"
)

// Pipeline 执行 ASR → LLM → TTS 流程
// 参考 backend-ng 的 Pipeline Mode 设计
type Pipeline struct {
	connCtx *ConnectionContext
	logger  *slog.Logger
}

// NewPipeline 创建 Pipeline 实例
func NewPipeline(connCtx *ConnectionContext) *Pipeline {
	return &Pipeline{
		connCtx: connCtx,
		logger:  connCtx.GetLogger(),
	}
}

// ProcessAudio 处理音频输入，执行完整的 ASR → LLM → TTS 流程
func (p *Pipeline) ProcessAudio(ctx context.Context, audioData []byte) error {
	p.logger.Info("Pipeline processing started", slog.Int("audio_size", len(audioData)))

	// TODO: 步骤 1: ASR - 音频转文本
	text, err := p.performASR(ctx, audioData)
	if err != nil {
		return errors.Wrap(err, errors.ErrASRFailed.Code, "ASR processing failed")
	}

	p.logger.Info("ASR completed", slog.String("text", text))

	// TODO: 步骤 2: LLM - 文本生成响应（流式）
	responseChan, err := p.performLLM(ctx, text)
	if err != nil {
		return errors.Wrap(err, errors.ErrLLMFailed.Code, "LLM processing failed")
	}

	// TODO: 步骤 3: TTS - 响应文本转音频（流式）
	audioChan, err := p.performTTS(ctx, responseChan)
	if err != nil {
		return errors.Wrap(err, errors.ErrTTSFailed.Code, "TTS processing failed")
	}

	// TODO: 步骤 4: 发送流式响应到客户端
	// 这部分逻辑在 WebSocket handler 中实现
	_ = audioChan

	p.logger.Info("Pipeline processing completed")
	return nil
}

// performASR 执行语音识别
func (p *Pipeline) performASR(ctx context.Context, audioData []byte) (string, error) {
	asr := p.connCtx.GetASR()
	if asr == nil {
		return "", fmt.Errorf("ASR provider not initialized")
	}

	// TODO: 调用 ASR Provider
	text, err := asr.Transcribe(ctx, audioData)
	if err != nil {
		p.logger.Error("ASR failed", slog.String("error", err.Error()))
		return "", err
	}

	return text, nil
}

// performLLM 执行语言模型推理
func (p *Pipeline) performLLM(ctx context.Context, userInput string) (<-chan string, error) {
	llm := p.connCtx.GetLLM()
	if llm == nil {
		return nil, fmt.Errorf("LLM provider not initialized")
	}

	// TODO: 调用 LLM Provider（流式响应）
	responseChan, err := llm.Chat(ctx, userInput)
	if err != nil {
		p.logger.Error("LLM failed", slog.String("error", err.Error()))
		return nil, err
	}

	return responseChan, nil
}

// performTTS 执行文本转语音
func (p *Pipeline) performTTS(ctx context.Context, textChan <-chan string) (<-chan []byte, error) {
	tts := p.connCtx.GetTTS()
	if tts == nil {
		return nil, fmt.Errorf("TTS provider not initialized")
	}

	// TODO: 调用 TTS Provider（流式合成）
	audioChan, err := tts.Synthesize(ctx, textChan)
	if err != nil {
		p.logger.Error("TTS failed", slog.String("error", err.Error()))
		return nil, err
	}

	return audioChan, nil
}

// AnalyzeImageAsync 异步处理图像（VLM）
func (p *Pipeline) AnalyzeImageAsync(ctx context.Context, imageData []byte) {
	// TODO: 实现异步 VLM 处理
	// 分析结果可以注入到 LLM 上下文中

	vlm := p.connCtx.GetVLM()
	if vlm == nil {
		p.logger.Warn("VLM provider not initialized, skipping image analysis")
		return
	}

	go func() {
		resultChan := vlm.AnalyzeImageAsync(ctx, imageData)

		select {
		case result := <-resultChan:
			if result.Error != nil {
				p.logger.Error("VLM analysis failed", slog.String("error", result.Error.Error()))
				return
			}

			p.logger.Info("VLM analysis completed", slog.String("description", result.Description))

			// TODO: 将视觉信息注入到 LLM 上下文
			// 例如：p.connCtx.GetLLM().AppendMessage("system", "视觉信息: " + result.Description)

		case <-ctx.Done():
			p.logger.Info("VLM analysis cancelled")
			return
		}
	}()
}

// HandleInterrupt 处理中断逻辑
func (p *Pipeline) HandleInterrupt() {
	// TODO: 实现中断逻辑
	// - 停止当前的 ASR/LLM/TTS 处理
	// - 清理资源
	// - 通知客户端

	p.logger.Info("Pipeline interrupted")
	p.connCtx.Cancel()
}
