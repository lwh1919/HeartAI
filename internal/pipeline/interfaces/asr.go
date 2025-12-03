package interfaces

import "context"

// ASRClientParams ASR 客户端初始化参数
type ASRClientParams struct {
	ReqCtx context.Context // 请求级上下文
	ReqID  string          // 请求 ID（用于日志追踪）
}

// ASRClient 语音识别客户端接口
type ASRClient interface {
	// Init 初始化客户端（每个请求调用一次）
	Init(params ASRClientParams)

	// SendAudio 发送音频数据进行识别
	// 返回识别的文本和错误
	SendAudio(audio []byte) (string, error)

	// ProviderName 返回 Provider 名称（用于日志和监控）
	ProviderName() string
}
