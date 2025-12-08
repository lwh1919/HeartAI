package websocket

import demov1 "demo/api/generated/demo/v1"

// IConnection WebSocket 连接接口
// 用于测试时 Mock
type IConnection interface {
	// GetID 获取连接 ID
	GetID() string

	// SendProtoMessage 发送 Proto 消息
	SendProtoMessage(msg *demov1.Message) error

	// ReadProtoMessage 读取 Proto 消息
	ReadProtoMessage() (*demov1.Message, error)

	// WriteMessage 写入原始消息
	WriteMessage(messageType int, data []byte) error

	// ReadMessage 读取原始消息
	ReadMessage() (int, []byte, error)

	// Close 关闭连接
	Close() error

	// IsNormalClose 检查是否正常关闭
	IsNormalClose(err error) bool
}

