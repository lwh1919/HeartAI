package websocket

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	demov1 "demo/api/generated/demo/v1"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v4"
	"google.golang.org/protobuf/proto"
)

// Connection 封装 WebSocket 连接
// - Connection 自己负责 Upgrade
// - 自动启动心跳（Upgrade 成功后）
// - pongCh 用于同步等待 Pong 响应
type Connection struct {
	ws           *websocket.Conn
	mu           sync.Mutex
	connectionID string
	logger       *slog.Logger

	// 心跳相关
	heartbeatCancel context.CancelFunc
	heartbeatOnce   sync.Once
	pingInterval    time.Duration
	pingTimeout     time.Duration
	maxFailures     int
	failures        int
	pongCh          chan struct{}
}

// NewConnection 创建 Connection（还未建立 WebSocket 连接）
func NewConnection(logger *slog.Logger) *Connection {
	connID := fmt.Sprintf("conn_%d", time.Now().UnixNano())
	return &Connection{
		connectionID: connID,
		logger:       logger.With(slog.String("conn_id", connID)),
		pingInterval: 3 * time.Second,
		pingTimeout:  3 * time.Second,
		maxFailures:  3,
		pongCh:       make(chan struct{}, 1),
	}
}

// UpgradeWebSocket 升级 HTTP 连接为 WebSocket 连接
// 升级成功后自动启动心跳
func (c *Connection) UpgradeWebSocket(ctx echo.Context) error {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  4096,
		WriteBufferSize: 4096,
		CheckOrigin: func(r *http.Request) bool {
			// TODO: 生产环境应该检查 Origin
			return true
		},
	}

	ws, err := upgrader.Upgrade(ctx.Response(), ctx.Request(), nil)
	if err != nil {
		return fmt.Errorf("failed to upgrade connection: %w", err)
	}

	// 设置消息大小上限（1MB，防止恶意大消息攻击）
	ws.SetReadLimit(1 << 20)

	c.mu.Lock()
	c.ws = ws
	c.mu.Unlock()

	// 配置心跳处理器并启动心跳
	c.configureHeartbeatHandlers()
	c.startHeartbeat()

	c.logger.Info("WebSocket connection established")

	return nil
}

// configureHeartbeatHandlers 配置 Ping/Pong 处理器
func (c *Connection) configureHeartbeatHandlers() {
	// 处理客户端发来的 Ping（服务端自动回复 Pong）
	c.ws.SetPingHandler(func(appData string) error {
		c.mu.Lock()
		ws := c.ws
		if ws == nil {
			c.mu.Unlock()
			return nil
		}
		deadline := time.Now().Add(c.pingTimeout)
		err := ws.WriteControl(websocket.PongMessage, []byte(appData), deadline)
		c.mu.Unlock()
		return err
	})

	// 处理客户端回复的 Pong
	c.ws.SetPongHandler(func(appData string) error {
		c.recordPong()
		return nil
	})
}

// startHeartbeat 启动心跳循环
func (c *Connection) startHeartbeat() {
	c.heartbeatOnce.Do(func() {
		ctx, cancel := context.WithCancel(context.Background())

		c.mu.Lock()
		c.heartbeatCancel = cancel
		c.mu.Unlock()

		go c.heartbeatLoop(ctx)

		c.logger.Info("Heartbeat started",
			slog.Duration("ping_interval", c.pingInterval),
			slog.Int("max_failures", c.maxFailures))
	})
}

// heartbeatLoop 心跳循环（参考 backend-ng）
// 每次 Ping 后等待 Pong 响应，超时则计入 failures
func (c *Connection) heartbeatLoop(ctx context.Context) {
	ticker := time.NewTicker(c.pingInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			c.logger.Info("Heartbeat stopped")
			return

		case <-ticker.C:
			// 发送 Ping
			if err := c.sendPing(); err != nil {
				c.logger.Warn("Heartbeat ping failed",
					slog.String("error", err.Error()))
				c.Close()
				return
			}

			// 等待 Pong 响应（关键：消费 pongCh）
			timer := time.NewTimer(c.pingTimeout)
			select {
			case <-ctx.Done():
				timer.Stop()
				return

			case <-timer.C:
				// Pong 超时
				failures := c.incrementFailures()
				if failures >= c.maxFailures {
					c.logger.Warn("Heartbeat timeout reached, closing connection",
						slog.Int("failures", failures))
					c.Close()
					return
				}
				c.logger.Debug("Pong timeout, incrementing failures",
					slog.Int("failures", failures))

			case <-c.pongCh:
				// 收到 Pong，一切正常
				timer.Stop()
			}
		}
	}
}

// sendPing 发送 Ping 消息
func (c *Connection) sendPing() error {
	c.mu.Lock()
	ws := c.ws
	if ws == nil {
		c.mu.Unlock()
		return errors.New("websocket connection not established")
	}
	deadline := time.Now().Add(c.pingTimeout)
	err := ws.WriteControl(websocket.PingMessage, nil, deadline)
	c.mu.Unlock()

	if err != nil {
		return err
	}

	c.logger.Debug("Ping sent")
	return nil
}

// recordPong 记录 Pong 响应
func (c *Connection) recordPong() {
	c.mu.Lock()
	c.failures = 0
	c.mu.Unlock()

	// 非阻塞通知 Pong 通道（被 heartbeatLoop 消费）
	select {
	case c.pongCh <- struct{}{}:
	default:
	}

	c.logger.Debug("Pong received")
}

// incrementFailures 增加失败计数并返回当前值
func (c *Connection) incrementFailures() int {
	c.mu.Lock()
	c.failures++
	failures := c.failures
	c.mu.Unlock()
	return failures
}

// WriteMessage 发送消息（线程安全）
func (c *Connection) WriteMessage(messageType int, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.ws == nil {
		return errors.New("websocket connection not established")
	}

	return c.ws.WriteMessage(messageType, data)
}

// ReadMessage 读取消息
func (c *Connection) ReadMessage() (int, []byte, error) {
	c.mu.Lock()
	ws := c.ws
	c.mu.Unlock()

	if ws == nil {
		return -1, nil, errors.New("websocket connection not established")
	}

	return ws.ReadMessage()
}

// Close 关闭连接
func (c *Connection) Close() error {
	c.mu.Lock()

	ws := c.ws
	if ws == nil {
		c.mu.Unlock()
		return nil
	}

	c.ws = nil
	cancel := c.heartbeatCancel
	c.heartbeatCancel = nil
	c.mu.Unlock()

	// 停止心跳
	if cancel != nil {
		cancel()
	}

	c.logger.Info("Closing WebSocket connection")

	return ws.Close()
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

// SendProtoMessage 发送 Protobuf 消息（线程安全）
func (c *Connection) SendProtoMessage(msg *demov1.Message) error {
	data, err := proto.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal proto message: %w", err)
	}

	return c.WriteMessage(websocket.BinaryMessage, data)
}

// ReadProtoMessage 读取 Protobuf 消息
func (c *Connection) ReadProtoMessage() (*demov1.Message, error) {
	messageType, data, err := c.ReadMessage()
	if err != nil {
		return nil, err
	}

	if messageType != websocket.BinaryMessage {
		return nil, fmt.Errorf("expected binary message, got %d", messageType)
	}

	var msg demov1.Message
	if err := proto.Unmarshal(data, &msg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal proto message: %w", err)
	}

	return &msg, nil
}
