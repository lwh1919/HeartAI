package interfaces

import "context"

// TTSClientParams TTS 客户端初始化参数
type TTSClientParams struct {
	Ctx    context.Context // 请求级上下文
	ReqID  string          // 请求 ID
	Voice  string          // 声音配置（可选）
	Format string          // 音频格式（可选，如 "pcm", "mp3"）
}

// TTSResponse TTS 响应结构
type TTSResponse struct {
	Audio  []byte // 音频数据
	Error  error  // 错误信息
	IsLast bool   // 是否为最后一帧
}

// TTSClient 语音合成客户端接口
type TTSClient interface {
	// Init 初始化客户端（每个请求调用一次）
	Init(params TTSClientParams)

	// Connect 建立连接并准备接收文本
	// responseChan: TTS 音频输出 channel
	// ready: 连接就绪信号（可以开始发送文本）
	Connect(responseChan chan TTSResponse, ready chan bool)

	// SendText 发送文本进行合成（流式输入）
	SendText(text string) error

	// Finish 标记文本发送完成，等待所有音频生成
	Finish() error

	// ProviderName 返回 Provider 名称
	ProviderName() string
}
