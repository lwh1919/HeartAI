package mock

import (
	"context"
	"fmt"
	"time"

	"demo/internal/pipeline/interfaces"
)

// MockVLMProvider Mock 视觉理解实现
type MockVLMProvider struct{}

// NewMockVLMProvider 创建 Mock VLM Provider
func NewMockVLMProvider() interfaces.VLMProvider {
	return &MockVLMProvider{}
}

// AnalyzeImage 模拟图像分析
func (p *MockVLMProvider) AnalyzeImage(ctx context.Context, imageData []byte) (string, error) {
	// TODO: 实现真实的 VLM 逻辑
	// 这里返回模拟的分析结果

	// 模拟处理延迟
	select {
	case <-time.After(300 * time.Millisecond):
	case <-ctx.Done():
		return "", ctx.Err()
	}

	// 返回模拟的视觉描述
	return fmt.Sprintf("图像分析结果：\n用户表情：微笑\n用户外观：穿着休闲装\n用户动作：坐着\n环境：室内办公环境"), nil
}

// AnalyzeImageAsync 模拟异步图像分析
func (p *MockVLMProvider) AnalyzeImageAsync(ctx context.Context, imageData []byte) <-chan interfaces.VLMResult {
	resultChan := make(chan interfaces.VLMResult, 1)

	go func() {
		defer close(resultChan)

		// 模拟异步处理
		description, err := p.AnalyzeImage(ctx, imageData)

		select {
		case resultChan <- interfaces.VLMResult{
			Description: description,
			Error:       err,
		}:
		case <-ctx.Done():
		}
	}()

	return resultChan
}

