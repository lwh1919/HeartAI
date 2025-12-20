package websocket

// IConnection WebSocket 连接接口（只管字节流）
// 用于测试时 Mock
type IConnection interface {
	// GetID 获取连接 ID
	GetID() string

	// WriteMessage 写入原始消息
	WriteMessage(messageType int, data []byte) error

	// ReadMessage 读取原始消息
	ReadMessage() (int, []byte, error)

	// Close 关闭连接
	Close() error

	// IsNormalClose 检查是否正常关闭
	IsNormalClose(err error) bool
}
