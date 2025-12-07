package server

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/realtime/common"
	"demo/internal/realtime/connection"
	"demo/internal/realtime/processor"
	demowebsocket "demo/internal/websocket"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		// TODO: 生产环境应该检查 Origin
		return true
	},
}

// wsMessage WebSocket 消息包装（用于 channel 传递）
type wsMessage struct {
	Message *demov1.Message
	Error   error
}

// handleHealth 健康检查
func (s *Server) handleHealth(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]interface{}{
		"status":  "ok",
		"time":    time.Now().Format(time.RFC3339),
		"version": "1.0.0",
	})
}

// handleWebSocket 处理 WebSocket 连接
func (s *Server) handleWebSocket(c echo.Context) error {
	// 1. 生成连接 ID
	connID := fmt.Sprintf("conn_%d", time.Now().UnixNano())

	s.logger.Info("New WebSocket connection request",
		slog.String("conn_id", connID))

	// 2. 升级为 WebSocket 连接
	ws, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		s.logger.Error("Failed to upgrade to WebSocket",
			slog.String("error", err.Error()))
		return err
	}

	// 3. 创建 Connection 对象（Layer 1）
	conn := demowebsocket.NewConnection(ws, connID, s.logger)

	// 启动心跳
	conn.StartHeartbeat()

	// 4. 创建 ConnectionContext（Layer 2）
	connCtx := common.NewConnectionContext(
		c.Request().Context(),
		conn,
		s.logger,
	)

	// 5. 创建 ConnectionHandler（Layer 3）
	handler := connection.NewConnectionHandler(connection.NewConnectionHandlerParams{
		Logger:         s.logger,
		CharacterModel: s.characterModel,
		MemoryService:  s.memoryService,
	})
	// 设置用户 ID (如果需要用户认证，可以从请求中提取)
	handler.SetUserID(uuid.Nil) // 暂时使用 Nil，后续可以从 JWT 提取
	// 尝试从 query 参数注入 user_id（便于集成测试和真实记忆写入）
	if userIDStr := c.QueryParam("user_id"); userIDStr != "" {
		if userID, err := uuid.Parse(userIDStr); err == nil {
			handler.SetUserID(userID)
			s.logger.Debug("User ID injected from query",
				slog.String("conn_id", connID),
				slog.String("user_id", userID.String()))
		} else {
			s.logger.Warn("Invalid user_id query param",
				slog.String("conn_id", connID),
				slog.String("user_id", userIDStr))
		}
	}

	// 6. 创建 Pipeline Processor（Layer 4）
	messageProcessor := processor.NewProcessor(connCtx, processor.NewProcessorParams{
		Handler: handler,
		Logger:  s.logger,
	})

	// 7. 启动消息读取 goroutine
	s.logger.Info("Starting message reader goroutine",
		slog.String("conn_id", connID))

	// 记录连接开始时间，用于统计连接持续时间
	connectionStartTime := time.Now()

	// 创建消息 channel（缓冲区 2，避免阻塞）
	wsMessageChan := make(chan wsMessage, 2)

	// WebSocket 读取 goroutine
	go func() {
		defer func() {
			if r := recover(); r != nil {
				s.logger.Error("WebSocket reader goroutine panicked",
					slog.String("conn_id", connID),
					slog.Any("panic", r))
			}
		}()

		for {
			// 读取 Protobuf 消息
			msg, err := conn.ReadProtoMessage()

			// 发送到主循环
			select {
			case wsMessageChan <- wsMessage{Message: msg, Error: err}:
			case <-connCtx.Context().Done():
				// Context 取消，停止读取
				s.logger.Info("WebSocket reader stopped (context cancelled)",
					slog.String("conn_id", connID))
				return
			}

			// 如果读取出错，停止
			if err != nil {
				return
			}
		}
	}()

	// 8. 主循环（参考 backend-ng 的三路 select 设计）
	// 统一监听三个事件源：
	// - connCtx.Context().Done()：HTTP server shutdown 触发
	// - wsMessageChan：WebSocket 消息
	// - connCtx.ReportChan()：错误和关闭事件
	s.logger.Info("Starting main event loop",
		slog.String("conn_id", connID))

	for {
		select {
		case <-connCtx.Context().Done():
			// HTTP server shutdown 或 context 被取消
			s.logger.Info("Connection context cancelled (server shutdown)",
				slog.String("conn_id", connID))

			// 报告关闭事件（触发清理）
			connCtx.Report(&common.ReportClose{
				Error: connCtx.Context().Err(),
			})
			// 继续到下一次循环，由 ReportClose 处理清理

		case wsMsg := <-wsMessageChan:
			// WebSocket 消息或错误
			if wsMsg.Error != nil {
				// 读取错误（连接关闭或异常）
				if conn.IsNormalClose(wsMsg.Error) {
					s.logger.Info("WebSocket connection closed normally",
						slog.String("conn_id", connID))
				} else {
					s.logger.Error("WebSocket read error",
						slog.String("conn_id", connID),
						slog.String("error", wsMsg.Error.Error()))
				}

				// 报告关闭事件
				connCtx.Report(&common.ReportClose{Error: wsMsg.Error})
				// 继续到下一次循环，由 ReportClose 处理清理

			} else {
				// 处理消息
				if err := messageProcessor.HandleMessage(connCtx, wsMsg.Message); err != nil {
					s.logger.Error("Failed to handle message",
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
					if sendErr := conn.SendProtoMessage(errorMsg); sendErr != nil {
						s.logger.Error("Failed to send error message",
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
				s.logger.Info("WebSocket connection closed",
					slog.String("conn_id", connID),
					slog.String("event_type", "connection_closed"),
					slog.Float64("connection_duration_seconds", durationSeconds),
					slog.String("error", report.Error.Error()))

				// 清理资源（唯一的 Cancel() 调用点）
				// 注意：Cancel() 可能返回 "websocket: close sent" 错误（正常），忽略即可
				_ = connCtx.Cancel()

				return nil

			case *common.ReportError:
				// 处理严重错误（需要关闭连接）
				s.logger.Error("ReportError received",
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
				_ = conn.SendProtoMessage(errorMsg) // 忽略错误，连接可能已断开

				// 清理资源（唯一的 Cancel() 调用点）
				// 注意：Cancel() 可能返回 "websocket: close sent" 错误（正常），忽略即可
				_ = connCtx.Cancel()

				return report.Error

			default:
				s.logger.Warn("Unknown report type received",
					slog.String("conn_id", connID))
			}
		}
	}
}
