package processor

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/biz/domain/dialogue"
	"demo/internal/biz/usecase"
	"demo/internal/infra/ai"
	"demo/internal/infra/conversation"
	"demo/internal/interface/websocket/realtime/common"
)

// ========================================
// Connection 层 - 连接管理和消息路由
// 符合 DDD 架构：协议适配层 (Protocol Adapter)
// ========================================

// PipelineMessageProcessor 消息处理器（接口层）
// 职责：
// 1. WebSocket 消息路由和分发
// 2. 协议转换（Protobuf ↔ Usecase 参数）
// 3. 技术资源管理（SessionContext 所有者）
// 原则：薄的协议适配层，只调用应用层，不包含业务逻辑
type PipelineMessageProcessor struct {
	conversationUsecase *usecase.ConversationUsecase // 应用层（只调用它）
	aiFactory           *ai.Factory                  // 技术工具
	sessionCtx          *conversation.SessionContext // 持有 SessionContext（所有者）
	dialogue            *dialogue.RealtimeDialogue   // Dialogue 聚合根（领域对象）
	logger              *slog.Logger                 // 日志记录器

	// 记忆整合幂等性保护
	memoryConsolidateOnce sync.Once
}

// NewProcessorParams 创建参数
type NewProcessorParams struct {
	ConversationUsecase *usecase.ConversationUsecase
	AIFactory           *ai.Factory
	Logger              *slog.Logger
}

// NewProcessor 创建消息处理器
func NewProcessor(ctx *common.ConnectionContext, params NewProcessorParams) *PipelineMessageProcessor {
	return &PipelineMessageProcessor{
		conversationUsecase: params.ConversationUsecase,
		aiFactory:           params.AIFactory,
		logger:              params.Logger.With(slog.String("conn_id", ctx.GetConnID())),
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
// 用于清理资源和触发记忆整合（即使客户端没有发送 SESSION_END）
func (p *PipelineMessageProcessor) OnConnectionClose(ctx *common.ConnectionContext) {
	p.logger.InfoContext(ctx.Context(), "Connection closing, cleaning up resources")

	// 1. 清理 SessionContext（所有者职责）
	if p.sessionCtx != nil {
		if err := p.sessionCtx.Close(); err != nil {
			p.logger.ErrorContext(ctx.Context(), "Failed to close session context",
				slog.String("error", err.Error()))
		} else {
			p.logger.InfoContext(ctx.Context(), "Session context closed successfully")
		}
	}

	// 2. 结束对话并整合记忆（业务层职责）
	p.memoryConsolidateOnce.Do(func() {
		if p.dialogue != nil {
			if err := p.conversationUsecase.EndDialogue(context.Background(), p.dialogue); err != nil {
				p.logger.ErrorContext(ctx.Context(), "Failed to end dialogue",
					slog.String("error", err.Error()))
			}
		}
	})
}
