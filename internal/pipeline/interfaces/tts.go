package interfaces

import "context"

// TTSProvider 文本转语音接口
type TTSProvider interface {
	// Synthesize 将流式文本转换为流式音频
	// textStream: 输入的文本流 channel
	// 返回: 输出的音频流 channel 和错误
	Synthesize(ctx context.Context, textStream <-chan string) (<-chan []byte, error)
}
