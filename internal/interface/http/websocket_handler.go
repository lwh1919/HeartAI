package http

import (
	"log/slog"
	"net/http"
	"time"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/biz/usecase"
	"demo/internal/infra/ai"
	demowebsocket "demo/internal/infra/websocket"
	"demo/internal/interface/protocol"
	"demo/internal/interface/websocket/realtime/common"
	"demo/internal/interface/websocket/realtime/processor"

	"github.com/labstack/echo/v4"
)

// wsMessage WebSocket 消息包装（用于 channel 传递）
type wsMessage struct {
	Message *demov1.Message
	Error   error
}

// WebSocketHandler WebSocket 连接处理器（接口层）
// 职责：处理 WebSocket 连接和消息路由
type WebSocketHandler struct {
	conversationUsecase *usecase.ConversationUsecase
	aiFactory           *ai.Factory
	logger              *slog.Logger
}

// NewWebSocketHandler 创建 WebSocket 处理器
func NewWebSocketHandler(
	conversationUsecase *usecase.ConversationUsecase,
	aiFactory *ai.Factory,
	logger *slog.Logger,
) *WebSocketHandler {
	return &WebSocketHandler{
		conversationUsecase: conversationUsecase,
		aiFactory:           aiFactory,
		logger:              logger,
	}
}

// HandleHealth 健康检查
func (h *WebSocketHandler) HandleHealth(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]interface{}{
		"status":  "ok",
		"time":    time.Now().Format(time.RFC3339),
		"version": "1.0.0",
	})
}

// HandleWebSocket 处理 WebSocket 连接
func (h *WebSocketHandler) HandleWebSocket(c echo.Context) error {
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

	// 4. 创建 ConnectionContext（极简版）
	connCtx := common.NewConnectionContext(
		c.Request().Context(),
		conn,
		h.logger,
	)

	// 5. 创建 Pipeline Processor（协议适配层）
	messageProcessor := processor.NewProcessor(connCtx, processor.NewProcessorParams{
		ConversationUsecase: h.conversationUsecase,
		AIFactory:           h.aiFactory,
		Logger:              h.logger,
	})

	// 6. 启动消息读取 goroutine
	h.logger.Info("Starting message reader goroutine",
		slog.String("conn_id", connID))

	// 记录连接开始时间，用于统计连接持续时间
	connectionStartTime := time.Now()

	// 创建消息 channel（缓冲区 2，避免阻塞）
	wsMessageChan := make(chan wsMessage, 2)

	// WebSocket 读取 goroutine（加入 WaitGroup 追踪）
	connCtx.WaitGroupAdd()
	go func() {
		defer connCtx.WaitGroupDone()
		for {
			// 读取 Protobuf 消息
			msg, err := protocol.ReadProtoMessage(conn)

			// 发送到主循环
			select {
			case wsMessageChan <- wsMessage{Message: msg, Error: err}:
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

	// 7. 主循环（简化版：两路 select）
	// 监听两个事件源：
	// - connCtx.Context().Done()：HTTP server shutdown 触发
	// - wsMessageChan：WebSocket 消息
	h.logger.Info("Starting main event loop",
		slog.String("conn_id", connID))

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

		case wsMsg := <-wsMessageChan:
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
					errorMsg := &demov1.Message{
						Type:      demov1.MessageType_MESSAGE_TYPE_ERROR,
						RequestId: wsMsg.Message.RequestId,
						Data: &demov1.Message_ServerError{
							ServerError: &demov1.ServerErrorData{
								ReqId:   wsMsg.Message.RequestId,
								Code:    "message_handler_error",
								Message: err.Error(),
							},
						},
					}
					if sendErr := protocol.SendProtoMessage(conn, errorMsg); sendErr != nil {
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
			case *common.ReportClose:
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

			case *common.ReportError:
				// 处理严重错误（需要关闭连接）
				h.logger.Error("ReportError received",
					slog.String("conn_id", connID),
					slog.String("error", report.Error.Error()))

				// 发送错误消息到客户端
				errorMsg := &demov1.Message{
					Type:      demov1.MessageType_MESSAGE_TYPE_ERROR,
					RequestId: "",
					Data: &demov1.Message_ServerError{
						ServerError: &demov1.ServerErrorData{
							ReqId:   "",
							Code:    "internal_error",
							Message: report.Error.Error(),
						},
					},
				}
				_ = protocol.SendProtoMessage(conn, errorMsg) // 忽略错误，连接可能已断开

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
