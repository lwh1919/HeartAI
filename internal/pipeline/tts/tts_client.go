package tts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"demo/internal/pipeline/interfaces"

	"github.com/gorilla/websocket"
)

// TTSClient TTS 客户端（完全模仿 backend-ng）
type TTSClient struct {
	ctx          context.Context
	reqID        string
	isConnected  bool
	responseChan chan interfaces.TTSResponse
	mu           sync.Mutex
	client       interfaces.BaseTTSClient
	conn         *websocket.Conn
	name         string

	logger *slog.Logger
}

// newTTSClientWrapperParams TTS 客户端创建参数
type newTTSClientWrapperParams struct {
	BaseTTSClient interfaces.BaseTTSClient
	Logger        *slog.Logger
	Name          string
}

// newTTSClientWrapper 创建 TTS 客户端
func newTTSClientWrapper(params newTTSClientWrapperParams) *TTSClient {
	return &TTSClient{
		client:      params.BaseTTSClient,
		isConnected: false,
		logger:      params.Logger,
		name:        params.Name,
	}
}

// Init 初始化客户端
func (c *TTSClient) Init(params interfaces.TTSClientParams) {
	c.ctx = params.Ctx
	c.reqID = params.ReqID
	c.client.Init(params)
}

// Connect 连接到 TTS 服务（完全模仿 backend-ng）
func (c *TTSClient) Connect(responseChan chan interfaces.TTSResponse, ready chan bool) {
	defer close(ready)

	// 先强制关闭任何现有连接
	c.closeConnection()

	dialURL, dialHeader := c.client.GetDialInfo()

	// 使用局部变量建立连接，避免被其他 Connect 干扰
	conn, response, connErr := websocket.DefaultDialer.DialContext(c.ctx, dialURL, dialHeader)
	if connErr != nil {
		c.logger.ErrorContext(
			c.ctx,
			"Failed to connect to TTS client",
			slog.String("error", connErr.Error()),
		)

		responseChan <- interfaces.TTSResponse{
			Audio: nil,
			Error: connErr,
		}

		return
	}

	defer response.Body.Close()

	// 使用局部 conn 进行 SetSession，不依赖 c.conn
	writeMessage := func(message []byte) error {
		return conn.WriteMessage(c.client.GetAcceptMessageType(), message)
	}

	err := c.client.SetSession(writeMessage, conn.ReadMessage)
	if err != nil {
		c.logger.ErrorContext(
			c.ctx,
			"Failed to set session",
			slog.String("error", err.Error()),
		)
		conn.Close()

		responseChan <- interfaces.TTSResponse{
			Audio: nil,
			Error: err,
		}

		return
	}

	// SetSession 成功后，才更新共享状态
	c.mu.Lock()
	c.conn = conn
	c.responseChan = responseChan
	c.isConnected = true
	c.mu.Unlock()

	c.logger.InfoContext(c.ctx, "Connected to TTS client")

	go c.loopReceive()

	select {
	case <-c.ctx.Done():
		_ = c.Finish()
		c.closeConnection()
		return
	default:
	}

	ready <- true
}

// loopReceive 持续接收响应
func (c *TTSClient) loopReceive() {
	// 保存当前连接的引用，避免被新 Connect 覆盖
	// 这样旧的 loopReceive 只操作自己的连接，不会影响新连接
	responseChan := c.responseChan
	conn := c.conn
	ctx := c.ctx

	// 关闭自己的连接（不调用 c.closeConnection，避免影响新连接）
	closeMyConnection := func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		// 只有当前连接还是我们的连接时才设置 isConnected = false
		if c.conn == conn {
			c.isConnected = false
		}
		if conn != nil {
			conn.Close()
		}
	}

	defer close(responseChan)

	for {
		// 检查是否是当前活动连接
		c.mu.Lock()
		isCurrentConn := c.conn == conn
		c.mu.Unlock()
		if !isCurrentConn {
			// 已经被新连接替代，直接退出
			responseChan <- interfaces.TTSResponse{IsLast: true}
			return
		}

		if !c.isConnected {
			responseChan <- interfaces.TTSResponse{IsLast: true}
			return
		}

		select {
		case <-ctx.Done():
			// 尝试发送 Finish（可能失败，忽略错误）
			_ = c.Finish()
			closeMyConnection()
			responseChan <- interfaces.TTSResponse{IsLast: true}
			return
		default:
		}

		messageType, message, err := conn.ReadMessage()
		if err != nil {
			c.logger.ErrorContext(
				ctx,
				"Failed to receive message",
				slog.String("error", err.Error()),
			)
			closeMyConnection()

			responseChan <- interfaces.TTSResponse{
				Audio: nil,
				Error: err,
			}
			responseChan <- interfaces.TTSResponse{IsLast: true}

			return
		}

		if messageType != c.client.GetAcceptMessageType() {
			c.logger.ErrorContext(
				ctx,
				"Failed to receive message",
				slog.Any("message_type", messageType),
			)
			closeMyConnection()

			responseChan <- interfaces.TTSResponse{
				Audio: nil,
				Error: fmt.Errorf("unexpected message type: %d", messageType),
			}
			responseChan <- interfaces.TTSResponse{IsLast: true}

			return
		}

		audio, isFinish, err := c.client.ReceiveMessage(message, c.writeMessage)
		if err != nil {
			c.logger.ErrorContext(
				ctx,
				"Failed to process message",
				slog.String("error", err.Error()),
			)
			closeMyConnection()

			responseChan <- interfaces.TTSResponse{
				Audio: nil,
				Error: err,
			}
			responseChan <- interfaces.TTSResponse{IsLast: true}

			return
		}

		if len(audio) > 0 {
			responseChan <- interfaces.TTSResponse{
				Audio: audio,
				Error: nil,
			}
		}

		if isFinish {
			responseChan <- interfaces.TTSResponse{
				Audio:  nil,
				Error:  nil,
				IsLast: true,
			}

			closeMyConnection()

			return
		}
	}
}

// SendText 发送文本
func (c *TTSClient) SendText(text string) error {
	if text == "" {
		return nil
	}

	if !c.isConnected {
		return errors.New("not connected")
	}

	textMessage, err := c.client.MarshalTextMessage(text)
	if err != nil {
		return err
	}

	return c.writeMessage(textMessage)
}

// Finish 结束会话
func (c *TTSClient) Finish() error {
	if !c.isConnected {
		return errors.New("not connected")
	}

	finishMessage, err := c.client.MarshalFinishMessage()
	if err != nil {
		return err
	}

	c.logger.Debug("Sending finish message to TTS client")

	return c.writeMessage(finishMessage)
}

// closeConnection 关闭连接
func (c *TTSClient) closeConnection() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.isConnected = false

	if c.conn != nil {
		c.conn.Close()
	}
}

// writeMessage 写入消息
func (c *TTSClient) writeMessage(message []byte) error {
	if c.conn == nil {
		return errors.New("not connected")
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	return c.conn.WriteMessage(c.client.GetAcceptMessageType(), message)
}
