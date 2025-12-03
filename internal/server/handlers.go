package server

import (
	"fmt"
	"net/http"
	"time"

	"demo/internal/pipeline"
	asrmock "demo/internal/pipeline/asr/mock"
	llmmock "demo/internal/pipeline/llm/mock"
	ttsmock "demo/internal/pipeline/tts/mock"
	vlmmock "demo/internal/pipeline/vlm/mock"
	demowebsocket "demo/internal/websocket"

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
	// 生成连接 ID
	connID := fmt.Sprintf("conn_%d", time.Now().UnixNano())

	s.logger.Info("New WebSocket connection request", "conn_id", connID)

	// 升级为 WebSocket 连接
	ws, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		s.logger.Error("Failed to upgrade to WebSocket", "error", err)
		return err
	}

	// 创建 Connection 对象
	conn := demowebsocket.NewConnection(ws, connID, s.logger)

	// 注册连接
	s.wsManager.Register(conn)
	defer s.wsManager.Unregister(connID)

	// 启动心跳
	conn.StartHeartbeat()

	// TODO: 从数据库加载角色配置并创建 Clients
	// 这里使用 Mock Clients
	asr := asrmock.NewMockASRClient()
	llm := llmmock.NewMockLLMClient()
	tts := ttsmock.NewMockTTSClient()
	vlm := vlmmock.NewMockVLMClient()

	// 创建 Pipeline Context
	pipelineCtx := pipeline.NewConnectionContext(
		c.Request().Context(),
		connID,
		s.logger,
		asr,
		llm,
		tts,
		vlm,
	)
	defer pipelineCtx.Cancel()

	// 创建 Pipeline（需要 reqID）
	pipelineInstance := pipeline.NewPipeline(pipelineCtx, connID)

	// 消息处理循环
	for {
		// 读取客户端消息
		messageType, message, err := conn.ReadMessage()
		if err != nil {
			if conn.IsNormalClose(err) {
				s.logger.Info("WebSocket connection closed normally", "conn_id", connID)
			} else {
				s.logger.Error("WebSocket read error", "conn_id", connID, "error", err)
			}
			break
		}

		// 只处理二进制消息（音频数据）或文本消息（JSON）
		if messageType == websocket.BinaryMessage {
			// TODO: 处理音频数据
			s.logger.Debug("Received audio data", "conn_id", connID, "size", len(message))

			// 异步处理 Pipeline
			go func() {
				audioChan, err := pipelineInstance.ProcessAudio(pipelineCtx.Context(), message)
				if err != nil {
					s.logger.Error("Pipeline processing failed", "error", err)

					// 发送错误消息给客户端
					errMsg := pipeline.ServerMessage{
						Type: pipeline.MessageTypeError,
						Data: pipeline.ErrorData{
							Code:    "PIPELINE_ERROR",
							Message: err.Error(),
						},
					}
					conn.WriteJSON(errMsg)
					return
				}

				// 消费音频流并发送给客户端
				for audioData := range audioChan {
					if err := conn.WriteMessage(websocket.BinaryMessage, audioData); err != nil {
						s.logger.Error("Failed to send audio", "error", err)
						break
					}
				}
			}()

		} else if messageType == websocket.TextMessage {
			// TODO: 处理 JSON 消息（如 audio_start, audio_end, image_data 等）
			s.logger.Debug("Received text message", "conn_id", connID, "message", string(message))
		}
	}

	s.logger.Info("WebSocket handler exited", "conn_id", connID)
	return nil
}
