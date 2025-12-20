package mock

import (
	"context"
	"fmt"
	"time"

	"demo/internal/infra/ai/interfaces"
	"demo/internal/infra/ai/vlm"
	"log/slog"
)

// MockVLMClient Mock 视觉理解实现（完全无状态）
type MockVLMClient struct{}

// NewMockVLMClient 创建 Mock VLM Client
func NewMockVLMClient() *MockVLMClient {
	return &MockVLMClient{}
}

// AnalyzeImage 模拟图像分析（完全无状态）
func (c *MockVLMClient) AnalyzeImage(
	ctx context.Context,
	imageURL string,
	prompt string,
) (interfaces.VLMResponse, error) {
	// 模拟处理延迟
	select {
	case <-time.After(300 * time.Millisecond):
	case <-ctx.Done():
		return interfaces.VLMResponse{
			Error: ctx.Err(),
		}, ctx.Err()
	}

	// 返回模拟的视觉描述（包含传入的 prompt）
	description := fmt.Sprintf("图像分析结果（来自 %s，使用提示词：%s）：\n用户表情：微笑\n用户外观：穿着休闲装\n用户动作：坐着\n环境：室内办公环境", imageURL, prompt)

	return interfaces.VLMResponse{
		Description: description,
		Error:       nil,
	}, nil
}

// ProviderName 返回 Provider 名称
func (c *MockVLMClient) ProviderName() string {
	return "mock"
}

// RegisterTo 注册到指定的注册表
func RegisterTo(registry *vlm.Registry) {
	registry.MustRegister("mock", func(logger *slog.Logger) (interfaces.VLMClient, error) {
		return NewMockVLMClient(), nil
	})
}
