package websocket

import (
	"log/slog"
	"net/http"
	"time"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/biz/usecase"
	demowebsocket "demo/internal/infra/websocket"
	"demo/internal/interface/serialization"
	wscontext "demo/internal/interface/websocket/context"
	"demo/internal/interface/websocket/processor"

	"github.com/labstack/echo/v4"
)

// 常量定义
const (
	// messageChannelBuffer WebSocket 消息队列缓冲区大小
	messageChannelBuffer = 2
)

// WebSocketMessage WebSocket 消息包装（用于 channel 传递）
type WebSocketMessage struct {
	Message *demov1.Message
	Error   error
}

// Handler WebSocket 连接处理器
// 职责：处理 WebSocket 连接和消息路由
type Handler struct {
	conversationUsecase *usecase.Conversation
	logger              *slog.Logger
}

// NewHandler 创建 WebSocket 处理器
func NewHandler(
	conversationUsecase *usecase.Conversation,
	logger *slog.Logger,
) *Handler {
	return &Handler{
		conversationUsecase: conversationUsecase,
		logger:              logger,
	}
}

// HandleHealth 健康检查
func (h *Handler) HandleHealth(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]interface{}{
		"status":  "ok",
		"time":    time.Now().Format(time.RFC3339),
		"version": "1.0.0",
	})
}

// buildErrorMessage 构造错误消息
func buildErrorMessage(reqID, code, message string) *demov1.Message {
	return &demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_ERROR,
		RequestId: reqID,
		Data: &demov1.Message_ServerError{
			ServerError: &demov1.ServerErrorData{
				ReqId:   reqID,
				Code:    code,
				Message: message,
			},
		},
	}
}

// HandleWebSocket 处理 WebSocket 连接
func (h *Handler) HandleWebSocket(c echo.Context) error {
	// 1. 创建 Connection 对象（Layer 1）
	conn := demowebsocket.NewConnection(h.logger)

	// 2. 升级为 WebSocket 连接（自动启动心跳）
	if err := conn.UpgradeWebSocket(c); err != nil {
		h.logger.Error("Failed to upgrade to WebSocket",
			slog.String("error", err.Error()))
		return err
	}

	connID := conn.GetID()
	h.logger.Info("WebSocket connection established",
		slog.String("conn_id", connID))

	// 4. 创建 ConnectionContext
	connCtx := wscontext.NewConnectionContext(
		c.Request().Context(),
		conn,
		h.logger,
	)

	// 5. 创建 Pipeline Processor
	messageProcessor := processor.NewProcessor(connCtx, processor.MessageProcessorParams{
		ConversationUsecase: h.conversationUsecase,
		Logger:              h.logger,
	})

	// 6. 启动消息读取 goroutine
	// 记录连接开始时间，用于统计连接持续时间
	connectionStartTime := time.Now()

	// 创建消息 channel（缓冲区 2，避免阻塞）
	WebSocketMessageChan := make(chan WebSocketMessage, messageChannelBuffer)

	// WebSocket 读取 goroutine（加入 WaitGroup 追踪）
	connCtx.WaitGroupAdd()
	go func() {
		defer connCtx.WaitGroupDone()
		for {
			// 读取 Protobuf 消息
			msg, err := serialization.ReadProtoMessage(conn)

			// 发送到主循环
			select {
			case WebSocketMessageChan <- WebSocketMessage{Message: msg, Error: err}:
			case <-connCtx.Context().Done():
				// Context 取消，停止读取
				h.logger.Info("WebSocket reader stopped (context cancelled)",
					slog.String("conn_id", connID))
				return
			}

			// 如果读取出错，停止
			if err != nil {
				return
			}
		}
	}()

	// 7. 主循环（简化版：三路 select）
	// 监听三个事件源：
	// - connCtx.Context().Done()：HTTP server shutdown 触发
	// - WebSocketMessageChan：WebSocket 消息
	// - connCtx.ReportChan()：内部事件报告
	for {
		select {
		case <-connCtx.Context().Done():
			// HTTP server shutdown 或 context 被取消
			h.logger.Info("Connection context cancelled (server shutdown)",
				slog.String("conn_id", connID))

			// 触发记忆整合
			messageProcessor.OnConnectionClose(connCtx)

			// 关闭 WebSocket 连接
			_ = conn.Close()

			return nil

		case wsMsg := <-WebSocketMessageChan:
			// WebSocket 消息或错误
			if wsMsg.Error != nil {
				// 读取错误（连接关闭或异常）
				durationSeconds := time.Since(connectionStartTime).Seconds()

				if conn.IsNormalClose(wsMsg.Error) {
					h.logger.Info("WebSocket connection closed normally",
						slog.String("conn_id", connID),
						slog.Float64("connection_duration_seconds", durationSeconds))
				} else {
					h.logger.Error("WebSocket read error",
						slog.String("conn_id", connID),
						slog.String("error", wsMsg.Error.Error()),
						slog.Float64("connection_duration_seconds", durationSeconds))
				}

				// 触发记忆整合
				messageProcessor.OnConnectionClose(connCtx)

				// 关闭 WebSocket 连接
				_ = conn.Close()

				return nil

			} else {
				// 路由消息到对应的处理器
				if err := messageProcessor.RouteMessage(connCtx, wsMsg.Message); err != nil {
					h.logger.Error("Failed to route message",
						slog.String("conn_id", connID),
						slog.String("type", wsMsg.Message.Type.String()),
						slog.String("error", err.Error()))

					// 发送错误消息给客户端
					errorMsg := buildErrorMessage(
						wsMsg.Message.RequestId,
						"message_handler_error",
						err.Error(),
					)
					if sendErr := serialization.SendProtoMessage(conn, errorMsg); sendErr != nil {
						h.logger.Error("Failed to send error message",
							slog.String("error", sendErr.Error()))
					}

					// 非致命错误，继续处理下一条消息
				}
			}

		case report := <-connCtx.ReportChan():
			// 事件报告（错误或关闭）
			// 这是唯一的清理路径
			switch report := report.(type) {
			case *wscontext.ReportClose:
				// 连接关闭（正常或异常）
				durationSeconds := time.Since(connectionStartTime).Seconds()
				h.logger.Info("WebSocket connection closed",
					slog.String("conn_id", connID),
					slog.String("event_type", "connection_closed"),
					slog.Float64("connection_duration_seconds", durationSeconds),
					slog.String("error", report.Error.Error()))

				// 触发记忆整合（在连接关闭前保存会话记忆）
				// 注意：即使用户没有主动发送 SESSION_END，也要整合记忆
				messageProcessor.OnConnectionClose(connCtx)

				// 清理资源（唯一的 Cancel() 调用点）
				// 注意：Cancel() 可能返回 "websocket: close sent" 错误（正常），忽略即可
				_ = connCtx.Cancel()

				return nil

			case *wscontext.ReportError:
				// 处理严重错误（需要关闭连接）
				h.logger.Error("ReportError received",
					slog.String("conn_id", connID),
					slog.String("error", report.Error.Error()))

				// 发送错误消息到客户端（使用工具函数）
				errorMsg := buildErrorMessage("", "internal_error", report.Error.Error())
				_ = serialization.SendProtoMessage(conn, errorMsg) // 忽略错误，连接可能已断开

				// 清理资源（唯一的 Cancel() 调用点）
				// 注意：Cancel() 可能返回 "websocket: close sent" 错误（正常），忽略即可
				_ = connCtx.Cancel()

				return report.Error

			default:
				h.logger.Warn("Unknown report type received",
					slog.String("conn_id", connID))
			}
		}
	}
}


