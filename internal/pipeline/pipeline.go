package pipeline

import (
	"log/slog"

	"demo/internal/pipeline/interfaces"
)

// Pipeline 简化版：只作为客户端调用的包装层
// 完整的 ASR → LLM → TTS 流程由上层（WebSocket handler）自己编排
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

// 注意：客户端是无状态的，不需要 InitClients
// 直接调用对应的方法并传入 ctx 和 reqID 即可
// 例如: asr.SendAudio(ctx, reqID, audio)

// GetASR 获取 ASR 客户端（用于直接调用）
func (p *Pipeline) GetASR() interfaces.ASRClient {
	return p.connCtx.GetASR()
}

// GetLLM 获取 LLM 客户端（用于直接调用）
func (p *Pipeline) GetLLM() interfaces.LLMClient {
	return p.connCtx.GetLLM()
}

// GetTTS 获取 TTS 客户端（用于直接调用）
func (p *Pipeline) GetTTS() interfaces.TTSClient {
	return p.connCtx.GetTTS()
}

// GetVLM 获取 VLM 客户端（用于直接调用）
func (p *Pipeline) GetVLM() interfaces.VLMClient {
	return p.connCtx.GetVLM()
}

// Cancel 取消当前请求
func (p *Pipeline) Cancel() {
	p.logger.Info("Pipeline cancelled")
	p.connCtx.Cancel()
}
