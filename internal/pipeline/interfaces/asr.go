package interfaces

import "context"

// ASRProvider 语音识别接口
type ASRProvider interface {
	// Transcribe 将音频转换为文本
	// audioData: PCM16 格式的音频数据
	// 返回: 识别的文本和错误
	Transcribe(ctx context.Context, audioData []byte) (string, error)
}
