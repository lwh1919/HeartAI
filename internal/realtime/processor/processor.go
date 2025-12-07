package processor

import (
	"context"
	"log/slog"
	"sync"

	"demo/internal/pipeline"
	"demo/internal/realtime/common"
	"demo/internal/realtime/connection"
)

// PipelineMessageProcessor 基于 Pipeline 架构的消息处理器
// 参考 backend-ng/internal/realtime/servers/pipeline/connection.go
type PipelineMessageProcessor struct {
	// ===== Connection 层字段 - 生命周期：整个连接期间 =====
	handler *connection.ConnectionHandler // 连接处理器（不变）
	logger  *slog.Logger                  // 日志记录器（共享）

	// ===== Request 层字段 - 生命周期：单个 reqId =====
	mu                 sync.RWMutex                   // 保护以下字段
	started            bool                           // 当前请求状态
	currentReqID       string                         // 当前请求 ID
	currentPipeline    *pipeline.Pipeline             // 当前 Pipeline 实例
	pipelineResponseCh chan pipeline.PipelineResponse // 当前响应通道
	cancelPipeline     context.CancelFunc             // 当前取消函数
	processingCtx      context.Context                // 当前处理上下文
	currentImageURL    string                         // 当前请求的图像 URL（从 SPEECH_START 获取）
}

// NewProcessorParams 创建参数
type NewProcessorParams struct {
	Handler *connection.ConnectionHandler
	Logger  *slog.Logger
}

// NewProcessor 创建 Pipeline 消息处理器
func NewProcessor(ctx *common.ConnectionContext, params NewProcessorParams) *PipelineMessageProcessor {
	return &PipelineMessageProcessor{
		handler: params.Handler,
		logger:  params.Logger.With(slog.String("conn_id", ctx.GetConnID())),
	}
}
