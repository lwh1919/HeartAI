package websocket

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Connection 封装 WebSocket 连接
// 参考 backend-ng 的 Connection 设计，包含心跳保活机制
type Connection struct {
	ws           *websocket.Conn
	mu           sync.Mutex
	connectionID string
	logger       *slog.Logger

	// 心跳相关
	heartbeatCancel context.CancelFunc
	pingInterval    time.Duration
	pongTimeout     time.Duration
	maxFailures     int
	failures        int
}

// NewConnection 创建 WebSocket 连接
func NewConnection(ws *websocket.Conn, connID string, logger *slog.Logger) *Connection {
	return &Connection{
		ws:           ws,
		connectionID: connID,
		logger:       logger.With(slog.String("conn_id", connID)),
		pingInterval: 3 * time.Second,
		pongTimeout:  3 * time.Second,
		maxFailures:  3,
	}
}

// StartHeartbeat 启动心跳保活
// 每 3 秒发送一次 Ping，超时 3 次后断开连接
func (c *Connection) StartHeartbeat() {
	ctx, cancel := context.WithCancel(context.Background())
	c.heartbeatCancel = cancel

	// 配置 Pong 处理器
	c.ws.SetPongHandler(func(string) error {
		c.mu.Lock()
		c.failures = 0 // 重置失败计数
		c.mu.Unlock()
		c.logger.Debug("Pong received")
		return nil
	})

	go func() {
		ticker := time.NewTicker(c.pingInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				c.logger.Info("Heartbeat stopped")
				return
			case <-ticker.C:
				if err := c.sendPing(); err != nil {
					c.logger.Error("Failed to send ping", slog.String("error", err.Error()))
					c.incrementFailures()

					if c.failures >= c.maxFailures {
						c.logger.Warn("Max heartbeat failures reached, closing connection")
						c.Close()
						return
					}
				}
			}
		}
	}()

	c.logger.Info("Heartbeat started",
		slog.Duration("ping_interval", c.pingInterval),
		slog.Int("max_failures", c.maxFailures),
	)
}

// sendPing 发送 Ping 消息
func (c *Connection) sendPing() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	deadline := time.Now().Add(c.pongTimeout)
	if err := c.ws.WriteControl(websocket.PingMessage, nil, deadline); err != nil {
		return fmt.Errorf("failed to write ping: %w", err)
	}

	c.logger.Debug("Ping sent")
	return nil
}

// incrementFailures 增加失败计数
func (c *Connection) incrementFailures() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failures++
}

// WriteJSON 发送 JSON 消息（线程安全）
func (c *Connection) WriteJSON(v interface{}) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.ws == nil {
		return fmt.Errorf("websocket connection not established")
	}

	if err := c.ws.WriteJSON(v); err != nil {
		return fmt.Errorf("failed to write JSON: %w", err)
	}

	return nil
}

// WriteMessage 发送消息（线程安全）
func (c *Connection) WriteMessage(messageType int, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.ws == nil {
		return fmt.Errorf("websocket connection not established")
	}

	if err := c.ws.WriteMessage(messageType, data); err != nil {
		return fmt.Errorf("failed to write message: %w", err)
	}

	return nil
}

// ReadMessage 读取消息
func (c *Connection) ReadMessage() (int, []byte, error) {
	if c.ws == nil {
		return -1, nil, fmt.Errorf("websocket connection not established")
	}

	return c.ws.ReadMessage()
}

// Close 关闭连接
func (c *Connection) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.heartbeatCancel != nil {
		c.heartbeatCancel()
		c.heartbeatCancel = nil
	}

	if c.ws == nil {
		return nil
	}

	c.logger.Info("Closing WebSocket connection")

	// 发送关闭消息
	err := c.ws.WriteControl(
		websocket.CloseMessage,
		websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
		time.Now().Add(time.Second),
	)

	// 关闭连接
	closeErr := c.ws.Close()
	c.ws = nil

	if err != nil {
		return err
	}
	return closeErr
}

// GetID 获取连接 ID
func (c *Connection) GetID() string {
	return c.connectionID
}

// IsNormalClose 检查错误是否为正常关闭
func (c *Connection) IsNormalClose(err error) bool {
	if err == nil {
		return true
	}

	return websocket.IsCloseError(err,
		websocket.CloseNormalClosure,
		websocket.CloseGoingAway,
		websocket.CloseNoStatusReceived,
	)
}
