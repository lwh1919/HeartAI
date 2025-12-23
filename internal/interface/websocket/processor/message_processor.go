package processor

import (
	"context"
	"log/slog"
	"sync/atomic"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/biz/domain/core/conversation"
	"demo/internal/biz/usecase"
	wscontext "demo/internal/interface/websocket/context"
)

// MessageProcessor 消息处理器（用户接口层）
// 职责：
// 1. 协议转换（Protobuf ↔ 方法调用）
// 2. 路由消息到应用层
// 3. 持有Session（连接期间）
//
// DDD定位：用户接口层
// 不持有：
// - ❌ 不持有基础层对象（aiFactory、clientPool）
// - ✅ 只持有Session（领域对象）
type MessageProcessor struct {
	conversationUsecase *usecase.Conversation
	logger              *slog.Logger

	// 持有Session（连接期间）⭐
	session *conversation.ConversationSession

	// 协议层临时状态
	lastImageURL string

	// 避免重复关闭（模仿backend-ng的started标志）⭐
	sessionClosed atomic.Bool
}

// MessageProcessorParams 创建参数
type MessageProcessorParams struct {
	ConversationUsecase *usecase.Conversation
	Logger              *slog.Logger
}

// NewProcessor 创建消息处理器
func NewProcessor(ctx *wscontext.ConnectionContext, params MessageProcessorParams) *MessageProcessor {
	return &MessageProcessor{
		conversationUsecase: params.ConversationUsecase,
		logger:              params.Logger.With(slog.String("conn_id", ctx.GetConnID())),
	}
}

// RouteMessage 路由 WebSocket 消息到对应的 Request 层处理器
// 负责消息解析、reqId 提取、消息分发
// 生命周期：整个连接期间被重复调用（Connection 层）
// 线程安全：由主消息循环串行调用
// 参考 backend-ng/internal/realtime/servers/pipeline/connection.go:RouteMessage
func (p *MessageProcessor) RouteMessage(ctx *wscontext.ConnectionContext, msg *demov1.Message) error {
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
		// ✅ 不返回错误（backend-ng: DO NOT return error for unknown message types）
		return nil
	}
}

// OnConnectionClose 在 WebSocket 连接关闭时调用（模仿backend-ng的StopConnection）⭐
// 用于清理资源和触发记忆整合（即使客户端没有发送 SESSION_END）
func (p *MessageProcessor) OnConnectionClose(ctx *wscontext.ConnectionContext) {
	if p.session == nil {
		return
	}

	// 检查是否已经关闭过（使用atomic，模仿backend started标志）⭐
	if p.sessionClosed.Swap(true) {
		p.logger.DebugContext(ctx.Context(), "Session already closed, skipping")
		return
	}

	// 调用应用层关闭（模仿backend的StopConnection → OnPipelineStop）
	err := p.conversationUsecase.CloseSession(
		context.Background(),
		p.session,
	)
	if err != nil {
		p.logger.ErrorContext(ctx.Context(), "Failed to close session",
			slog.String("error", err.Error()))
	}
}
