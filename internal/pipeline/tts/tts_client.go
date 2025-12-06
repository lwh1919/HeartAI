package tts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"

	"demo/internal/pipeline/interfaces"

	"github.com/gorilla/websocket"
)

// TTSClient TTS 客户端上层封装（WebSocket 管理，并发安全）
// 参考 backend-ng 使用 atomic.Bool 避免数据竞争
type TTSClient struct {
	ctx          context.Context
	reqID        string
	isConnected  atomic.Bool // 使用 atomic.Bool 保证并发安全（参考 backend-ng/internal/realtime/servers/pipeline/connection.go:94）
	responseChan chan interfaces.TTSResponse
	mu           sync.Mutex // 保护 conn
	client       interfaces.BaseTTSClient
	conn         *websocket.Conn
	name         string

	logger *slog.Logger
}

// newTTSClientWrapperParams TTS 客户端创建参数（内部使用）
type newTTSClientWrapperParams struct {
	BaseTTSClient interfaces.BaseTTSClient
	Logger        *slog.Logger
	Name          string // Provider 名称（用于日志）
}

// newTTSClientWrapper 创建 TTS 客户端（内部工厂方法）
func newTTSClientWrapper(params newTTSClientWrapperParams) *TTSClient {
	client := &TTSClient{
		client: params.BaseTTSClient,
		logger: params.Logger,
		name:   params.Name,
	}
	// atomic.Bool 默认为 false，无需显式设置
	return client
}

// Init 初始化客户端（每个连接调用一次）
func (c *TTSClient) Init(params interfaces.TTSClientParams) {
	c.ctx = params.Ctx
	c.reqID = params.ReqID
	c.client.Init(params)
}

// Connect 连接到 TTS 服务并准备接收响应
func (c *TTSClient) Connect(responseChan chan interfaces.TTSResponse, ready chan bool) {
	c.responseChan = responseChan

	// 获取连接信息
	dialURL, dialHeader := c.client.GetDialInfo()

	// 建立 WebSocket 连接
	conn, response, connErr := websocket.DefaultDialer.DialContext(c.ctx, dialURL, dialHeader)
	if connErr != nil {
		// 记录详细的错误信息
		if response != nil {
			c.logger.Error("Failed to connect to TTS client",
				slog.String("req_id", c.reqID),
				slog.String("name", c.name),
				slog.String("url", dialURL),
				slog.Int("status_code", response.StatusCode),
				slog.String("status", response.Status),
				slog.String("error", connErr.Error()))
		} else {
			c.logger.Error("Failed to connect to TTS client",
				slog.String("req_id", c.reqID),
				slog.String("name", c.name),
				slog.String("url", dialURL),
				slog.String("error", connErr.Error()))
		}

		responseChan <- interfaces.TTSResponse{
			Audio: nil,
			Error: connErr,
		}

		close(ready) // 失败时也要关闭
		return
	}

	c.conn = conn
	c.isConnected.Store(true) // 原子操作设置连接状态

	c.logger.Info("Connected to TTS client",
		slog.String("req_id", c.reqID),
		slog.String("name", c.name))

	if response != nil && response.Body != nil {
		defer response.Body.Close()
	}

	// 设置会话（Connection → Session 握手）
	err := c.client.SetSession(c.writeMessage, c.conn.ReadMessage)
	if err != nil {
		c.logger.Error("Failed to set TTS session",
			slog.String("req_id", c.reqID),
			slog.String("error", err.Error()))
		c.closeConnection()

		responseChan <- interfaces.TTSResponse{
			Audio: nil,
			Error: err,
		}

		close(ready) // 失败时也要关闭
		return
	}

	// 启动消息接收循环
	go c.loopReceive()

	// 监听 context 取消
	go func() {
		<-c.ctx.Done()

		// 只在连接仍然活跃时才发送 Finish 消息
		if c.isConnected.Load() {
			if err := c.Finish(); err != nil {
				// 连接可能已经被 loopReceive 关闭，这是正常的
				c.logger.Debug("TTS finish message not sent (connection already closed)",
					slog.String("req_id", c.reqID))
			}
		}

		c.closeConnection()
	}()

	// 通知连接就绪（成功）
	ready <- true
	close(ready)
}

// loopReceive 持续接收 TTS 响应
func (c *TTSClient) loopReceive() {
	// ✅ 不关闭 responseChan，由上层管理生命周期（参考 backend-ng）
	// 通过 IsLast 标志表示结束，避免 "send on closed channel" panic

	for {
		if !c.isConnected.Load() { // 原子操作读取连接状态
			return
		}

		// 检查 context 是否取消
		select {
		case <-c.ctx.Done():
			c.logger.Info("TTS context cancelled, stopping receive loop",
				slog.String("req_id", c.reqID))
			err := c.Finish()
			if err != nil {
				c.logger.Error("Failed to finish TTS", slog.String("error", err.Error()))
			}
			c.closeConnection()
			return
		default:
		}

		// 读取消息
		messageType, message, err := c.conn.ReadMessage()
		if err != nil {
			c.logger.Error("Failed to receive TTS message",
				slog.String("req_id", c.reqID),
				slog.String("error", err.Error()))
			c.closeConnection()

			// ✅ 使用 select-default 防止在 channel 已满/关闭时 panic
			select {
			case c.responseChan <- interfaces.TTSResponse{
				Audio: nil,
				Error: err,
			}:
			default:
				c.logger.Warn("Failed to send TTS error response (channel full or closed)",
					slog.String("req_id", c.reqID))
			}

			return
		}

		// 验证消息类型
		if messageType != c.client.GetAcceptMessageType() {
			c.logger.Error("Unexpected TTS message type",
				slog.String("req_id", c.reqID),
				slog.Int("message_type", messageType))
			c.closeConnection()

			select {
			case c.responseChan <- interfaces.TTSResponse{
				Audio: nil,
				Error: fmt.Errorf("unexpected message type: %d", messageType),
			}:
			default:
				c.logger.Warn("Failed to send TTS error response (channel full or closed)",
					slog.String("req_id", c.reqID))
			}

			return
		}

		// 处理消息
		audio, isFinish, err := c.client.ReceiveMessage(message, c.writeMessage)
		if err != nil {
			c.logger.Error("Failed to process TTS message",
				slog.String("req_id", c.reqID),
				slog.String("error", err.Error()))
			c.closeConnection()

			select {
			case c.responseChan <- interfaces.TTSResponse{
				Audio: nil,
				Error: err,
			}:
			default:
				c.logger.Warn("Failed to send TTS error response (channel full or closed)",
					slog.String("req_id", c.reqID))
			}

			return
		}

		// 发送音频数据
		if len(audio) > 0 {
			select {
			case c.responseChan <- interfaces.TTSResponse{
				Audio:  audio,
				Error:  nil,
				IsLast: false,
			}:
			default:
				c.logger.Warn("Failed to send TTS audio response (channel full or closed)",
					slog.String("req_id", c.reqID))
				c.closeConnection()
				return
			}
		}

		// 检查是否结束
		if isFinish {
			c.logger.Info("TTS session finished",
				slog.String("req_id", c.reqID))

			select {
			case c.responseChan <- interfaces.TTSResponse{
				Audio:  nil,
				Error:  nil,
				IsLast: true,
			}:
			default:
				c.logger.Warn("Failed to send TTS final response (channel full or closed)",
					slog.String("req_id", c.reqID))
			}

			c.closeConnection()
			return
		}
	}
}

// SendText 发送文本进行语音合成
func (c *TTSClient) SendText(text string) error {
	if text == "" {
		return nil
	}

	if !c.isConnected.Load() { // 原子操作读取连接状态
		return errors.New("TTS client not connected")
	}

	textMessage, err := c.client.MarshalTextMessage(text)
	if err != nil {
		return fmt.Errorf("marshal text message: %w", err)
	}

	c.logger.Debug("Sending text to TTS",
		slog.String("req_id", c.reqID),
		slog.String("text", text))

	return c.writeMessage(textMessage)
}

// Finish 结束会话（发送结束消息）
func (c *TTSClient) Finish() error {
	if !c.isConnected.Load() { // 原子操作读取连接状态
		return errors.New("TTS client not connected")
	}

	finishMessage, err := c.client.MarshalFinishMessage()
	if err != nil {
		return fmt.Errorf("marshal finish message: %w", err)
	}

	c.logger.Debug("Sending finish message to TTS",
		slog.String("req_id", c.reqID))

	return c.writeMessage(finishMessage)
}

// closeConnection 关闭 WebSocket 连接
func (c *TTSClient) closeConnection() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.isConnected.Store(false) // 原子操作设置连接状态

	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}
}

// writeMessage 写入 WebSocket 消息（并发安全）
func (c *TTSClient) writeMessage(message []byte) error {
	if c.conn == nil {
		return errors.New("TTS client not connected")
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	return c.conn.WriteMessage(c.client.GetAcceptMessageType(), message)
}
