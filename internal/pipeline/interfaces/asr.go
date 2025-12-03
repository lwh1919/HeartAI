package interfaces

import "context"

// ASRClient 语音识别客户端接口（完全无状态，支持并发复用）
type ASRClient interface {
	// SendAudio 发送音频 URL 并返回识别的文本
	// ctx: 请求上下文，用于超时控制和取消
	// reqID: 请求 ID，用于日志追踪
	// audioURL: 音频文件的公网 URL（如 COS/OSS 链接）
	SendAudio(ctx context.Context, reqID string, audioURL string) (string, error)

	// ProviderName 返回 Provider 名称
	ProviderName() string
}
