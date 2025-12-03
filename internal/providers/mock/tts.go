package mock

import (
	"context"
	"time"

	"demo/internal/pipeline/interfaces"
)

// MockTTSProvider Mock 文本转语音实现
type MockTTSProvider struct{}

// NewMockTTSProvider 创建 Mock TTS Provider
func NewMockTTSProvider() interfaces.TTSProvider {
	return &MockTTSProvider{}
}

// Synthesize 模拟文本转语音（流式）
func (p *MockTTSProvider) Synthesize(ctx context.Context, textStream <-chan string) (<-chan []byte, error) {
	// TODO: 实现真实的 TTS 逻辑
	// 这里返回模拟的音频数据

	audioChan := make(chan []byte, 10)

	// 启动 goroutine 处理文本流
	go func() {
		defer close(audioChan)

		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-textStream:
				if !ok {
					// 文本流结束
					return
				}

				// 模拟处理延迟
				time.Sleep(100 * time.Millisecond)

				// 生成模拟音频数据（静音 PCM16）
				// 实际应该根据文本生成真实的音频
				mockAudio := make([]byte, 1024)
				// 填充静音数据（全零）

				select {
				case audioChan <- mockAudio:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	return audioChan, nil
}
