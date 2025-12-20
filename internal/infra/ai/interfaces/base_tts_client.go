package interfaces

import "net/http"

// BaseTTSClient 是所有 TTS 供应商实现的基础接口
// 每个供应商（如豆包、FishAudio）都需要实现这个接口
type BaseTTSClient interface {
	// Init 初始化客户端（每个连接调用一次）
	Init(params TTSClientParams)

	// GetDialInfo 返回 WebSocket 连接信息（URL 和 HTTP Header）
	GetDialInfo() (url string, header http.Header)

	// SetSession 建立会话（Connection -> Session 握手流程）
	// writeMessage: 向 WebSocket 写消息的函数
	// readMessage: 从 WebSocket 读消息的函数
	SetSession(writeMessage func(message []byte) error, readMessage func() (messageType int, message []byte, err error)) error

	// GetAcceptMessageType 返回期望接收的 WebSocket 消息类型
	// 例如：websocket.BinaryMessage 或 websocket.TextMessage
	GetAcceptMessageType() int

	// MarshalTextMessage 将文本序列化为可发送的消息（用于发送待合成的文本）
	MarshalTextMessage(text string) ([]byte, error)

	// MarshalFinishMessage 序列化结束消息（通知服务器结束会话）
	MarshalFinishMessage() ([]byte, error)

	// ReceiveMessage 接收并解析服务器消息
	// 返回：
	//   - audio: 音频数据（PCM）
	//   - isFinish: 是否是最后一条消息
	//   - err: 错误信息
	ReceiveMessage(message []byte, writeMessage func([]byte) error) (audio []byte, isFinish bool, err error)
}
