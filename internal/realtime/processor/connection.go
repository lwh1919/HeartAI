package processor

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/pipeline"
	"demo/internal/realtime/common"
	"demo/internal/realtime/connection"
)

// ========================================
// Connection 层 - 连接管理和消息路由
// 参考 backend-ng/internal/realtime/servers/pipeline/connection.go
// ========================================

// PipelineMessageProcessor 基于 Pipeline 架构的消息处理器
// 采用双层生命周期设计：Connection 层（整个连接期间）+ Request 层（单个 reqId）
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

	// ===== 记忆整合幂等性保护 =====
	// 参考 backend-ng: 使用 sync.Once 确保记忆整合在连接生命周期内只执行一次
	memoryConsolidateOnce sync.Once // 记忆整合只执行一次（防止重复调用）
}

// NewProcessorParams 创建参数
type NewProcessorParams struct {
	Handler *connection.ConnectionHandler
	Logger  *slog.Logger
}

// NewProcessor 创建 Pipeline 消息处理器
// 生命周期：整个连接期间（Connection 层）
func NewProcessor(ctx *common.ConnectionContext, params NewProcessorParams) *PipelineMessageProcessor {
	return &PipelineMessageProcessor{
		handler: params.Handler,
		logger:  params.Logger.With(slog.String("conn_id", ctx.GetConnID())),
	}
}

// RouteMessage 路由 WebSocket 消息到对应的 Request 层处理器
// 负责消息解析、reqId 提取、消息分发
// 生命周期：整个连接期间被重复调用（Connection 层）
// 线程安全：由主消息循环串行调用
// 参考 backend-ng/internal/realtime/servers/pipeline/connection.go:RouteMessage
func (p *PipelineMessageProcessor) RouteMessage(ctx *common.ConnectionContext, msg *demov1.Message) error {
	p.logger.DebugContext(ctx.Context(), "Routing message",
		slog.String("type", msg.Type.String()),
		slog.String("req_id", msg.RequestId))

	switch msg.Type {
	case demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_START:
		return p.onClientSessionStart(ctx, msg.GetClientSessionStart())
	case demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_END:
		return p.onClientSessionEnd(ctx, msg.GetClientSessionEnd())
	case demov1.MessageType_MESSAGE_TYPE_CLIENT_SPEECH_START:
		return p.onClientSpeechStart(ctx, msg.GetClientSpeechStart())
	case demov1.MessageType_MESSAGE_TYPE_CLIENT_SPEECH_END:
		return p.onClientSpeechEnd(ctx, msg.GetClientSpeechEnd())
	case demov1.MessageType_MESSAGE_TYPE_CLIENT_TEXT_INPUT:
		return p.onClientTextInput(ctx, msg.GetClientTextInput())
	default:
		p.logger.WarnContext(ctx.Context(), "Unknown message type",
			slog.String("type", msg.Type.String()))
		return fmt.Errorf("unknown message type: %s", msg.Type.String())
	}
}

// OnConnectionClose 在 WebSocket 连接关闭时调用
// 用于触发记忆整合（即使客户端没有发送 SESSION_END）
// 线程安全：由主消息循环调用
func (p *PipelineMessageProcessor) OnConnectionClose(ctx *common.ConnectionContext) {
	p.logger.InfoContext(ctx.Context(), "Connection closing, cleaning up resources")

	// 清理当前 Pipeline（如果有）
	if p.currentPipeline != nil {
		p.pipelineCleanup(ctx)
	}

	// 整合记忆（保存会话内容）
	// 使用 sync.Once 确保只执行一次（即使之前已经通过 SESSION_END 触发过）
	p.memoryConsolidateOnce.Do(func() {
		p.consolidateMemory(ctx)
	})
}
