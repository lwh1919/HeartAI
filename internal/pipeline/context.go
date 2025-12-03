package pipeline

import (
	"context"
	"log/slog"

	"demo/internal/pipeline/interfaces"
)

// ConnectionContext 管理单次 WebSocket 连接的生命周期
// 类似 backend-ng 的设计，管理连接级别的资源
type ConnectionContext struct {
	ctx    context.Context
	cancel context.CancelFunc
	connID string
	logger *slog.Logger

	// Client 实例（连接级复用）
	asr interfaces.ASRClient
	llm interfaces.LLMClient
	tts interfaces.TTSClient
	vlm interfaces.VLMClient
}

// NewConnectionContext 创建连接上下文
func NewConnectionContext(
	ctx context.Context,
	connID string,
	logger *slog.Logger,
	asr interfaces.ASRClient,
	llm interfaces.LLMClient,
	tts interfaces.TTSClient,
	vlm interfaces.VLMClient,
) *ConnectionContext {
	ctxWithCancel, cancel := context.WithCancel(ctx)

	return &ConnectionContext{
		ctx:    ctxWithCancel,
		cancel: cancel,
		connID: connID,
		logger: logger.With(slog.String("conn_id", connID)),
		asr:    asr,
		llm:    llm,
		tts:    tts,
		vlm:    vlm,
	}
}

// Context 返回 context.Context
func (c *ConnectionContext) Context() context.Context {
	return c.ctx
}

// Cancel 取消上下文并清理资源
func (c *ConnectionContext) Cancel() {
	c.logger.Info("Cancelling connection context")
	c.cancel()

	// TODO: 清理 Provider 资源（如果需要）
}

// GetConnID 获取连接 ID
func (c *ConnectionContext) GetConnID() string {
	return c.connID
}

// GetLogger 获取日志记录器
func (c *ConnectionContext) GetLogger() *slog.Logger {
	return c.logger
}

// GetASR 获取 ASR Client
func (c *ConnectionContext) GetASR() interfaces.ASRClient {
	return c.asr
}

// GetLLM 获取 LLM Client
func (c *ConnectionContext) GetLLM() interfaces.LLMClient {
	return c.llm
}

// GetTTS 获取 TTS Client
func (c *ConnectionContext) GetTTS() interfaces.TTSClient {
	return c.tts
}

// GetVLM 获取 VLM Client
func (c *ConnectionContext) GetVLM() interfaces.VLMClient {
	return c.vlm
}
