package mock

import (
	"context"
	"time"

	"demo/internal/pipeline/interfaces"
)

// MockASRProvider Mock 语音识别实现
type MockASRProvider struct{}

// NewMockASRProvider 创建 Mock ASR Provider
func NewMockASRProvider() interfaces.ASRProvider {
	return &MockASRProvider{}
}

// Transcribe 模拟语音识别
func (p *MockASRProvider) Transcribe(ctx context.Context, audioData []byte) (string, error) {
	// TODO: 实现真实的 ASR 逻辑
	// 这里返回模拟识别结果

	// 模拟处理延迟
	select {
	case <-time.After(100 * time.Millisecond):
	case <-ctx.Done():
		return "", ctx.Err()
	}

	// 返回模拟识别文本
	return "你好，这是测试语音", nil
}
