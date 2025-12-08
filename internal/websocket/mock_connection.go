package websocket

import (
	"errors"
	"log/slog"
	"sync"

	demov1 "demo/api/generated/demo/v1"

	"google.golang.org/protobuf/proto"
)

// MockConnection 用于测试的 Mock WebSocket 连接
type MockConnection struct {
	connectionID string
	logger       *slog.Logger
	mu           sync.Mutex
	messages     []*demov1.Message // 记录发送的消息
	closed       bool
}

// NewMockConnection 创建 Mock 连接
func NewMockConnection(logger *slog.Logger) *MockConnection {
	return &MockConnection{
		connectionID: "mock-conn",
		logger:       logger,
		messages:     make([]*demov1.Message, 0),
	}
}

var ErrConnectionClosed = errors.New("connection closed")

// SendMessage 发送消息（Mock 实现，只记录消息）
func (c *MockConnection) SendMessage(msg *demov1.Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if c.closed {
		return ErrConnectionClosed
	}
	
	c.messages = append(c.messages, msg)
	c.logger.Debug("Mock: Message sent", slog.String("type", msg.Type.String()))
	return nil
}

// SendBinary 发送二进制消息（Mock 实现）
func (c *MockConnection) SendBinary(data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if c.closed {
		return ErrConnectionClosed
	}
	
	// 解析消息类型
	var msg demov1.Message
	if err := proto.Unmarshal(data, &msg); err == nil {
		c.messages = append(c.messages, &msg)
		c.logger.Debug("Mock: Binary message sent", slog.String("type", msg.Type.String()))
	}
	
	return nil
}

// Close 关闭连接（Mock 实现）
func (c *MockConnection) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	c.closed = true
	c.logger.Debug("Mock: Connection closed")
	return nil
}

// GetID 获取连接 ID（实现 Connection 接口）
func (c *MockConnection) GetID() string {
	return c.connectionID
}

// GetConnectionID 获取连接 ID（兼容旧接口）
func (c *MockConnection) GetConnectionID() string {
	return c.connectionID
}

// SendProtoMessage 发送 Proto 消息（Mock 实现）
func (c *MockConnection) SendProtoMessage(msg *demov1.Message) error {
	return c.SendMessage(msg)
}

// ReadProtoMessage 读取 Proto 消息（Mock 实现，不支持）
func (c *MockConnection) ReadProtoMessage() (*demov1.Message, error) {
	return nil, errors.New("mock connection does not support reading")
}

// WriteMessage 写入原始消息（Mock 实现）
func (c *MockConnection) WriteMessage(messageType int, data []byte) error {
	return c.SendBinary(data)
}

// ReadMessage 读取原始消息（Mock 实现，不支持）
func (c *MockConnection) ReadMessage() (int, []byte, error) {
	return 0, nil, errors.New("mock connection does not support reading")
}

// IsNormalClose 检查是否正常关闭（Mock 实现）
func (c *MockConnection) IsNormalClose(err error) bool {
	return errors.Is(err, ErrConnectionClosed)
}

// GetMessages 获取所有发送的消息（测试用）
func (c *MockConnection) GetMessages() []*demov1.Message {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	return append([]*demov1.Message{}, c.messages...)
}

// ClearMessages 清空消息记录（测试用）
func (c *MockConnection) ClearMessages() {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	c.messages = make([]*demov1.Message, 0)
}

