package mock

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"demo/internal/infra/ai/asr"
	"demo/internal/infra/ai/interfaces"
)

// MockASRClient Mock 语音识别实现（无状态，并发安全）
type MockASRClient struct{}

// NewMockASRClient 创建 Mock ASR Client
func NewMockASRClient() *MockASRClient {
	return &MockASRClient{}
}

// SendAudio 模拟语音识别（接受 URL）
func (c *MockASRClient) SendAudio(ctx context.Context, reqID string, audioURL string) (string, error) {
	// 模拟处理延迟
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(100 * time.Millisecond):
	}

	// 返回模拟的识别结果
	return fmt.Sprintf("这是模拟的语音识别结果: %s", audioURL), nil
}

// ProviderName 返回 Provider 名称
func (c *MockASRClient) ProviderName() string {
	return "mock"
}

func RegisterTo(registry *asr.Registry) {
	registry.MustRegister("mock", func(logger *slog.Logger) (interfaces.ASRClient, error) {
		return NewMockASRClient(), nil
	})
}
