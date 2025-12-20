package interfaces

import "context"

// TTSClientParams TTS 客户端初始化参数
type TTSClientParams struct {
	Ctx   context.Context // 连接级上下文（用于中断）
	ReqID string          // 请求 ID（用于日志追踪和作为 sessionID）
}

// TTSResponse TTS 响应结构
type TTSResponse struct {
	Audio  []byte // 音频数据（PCM 格式）
	Error  error  // 错误信息
	IsLast bool   // 是否是最后一条消息
}

// TTSClient TTS 客户端统一接口（上层封装）
type TTSClient interface {
	// Init 初始化客户端（每个连接调用一次）
	Init(params TTSClientParams)

	// Connect 连接到 TTS 服务并准备接收响应
	// responseChan: 用于接收音频数据的通道（客户端负责关闭）
	// ready: 连接就绪后会发送 true（调用方监听此通道）
	Connect(responseChan chan TTSResponse, ready chan bool)

	// SendText 发送文本进行语音合成（可多次调用）
	SendText(text string) error

	// Finish 结束会话（发送结束消息）
	Finish() error
}
