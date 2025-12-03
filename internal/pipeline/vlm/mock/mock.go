package mock

import (
	"context"
	"fmt"
	"time"

	"demo/internal/pipeline/interfaces"
)

// MockVLMClient Mock 视觉理解实现
type MockVLMClient struct {
	ctx    context.Context
	reqID  string
	prompt string
}

// NewMockVLMClient 创建 Mock VLM Client
func NewMockVLMClient() *MockVLMClient {
	return &MockVLMClient{}
}

// Init 初始化客户端
func (c *MockVLMClient) Init(connectionCtx context.Context, params interfaces.VLMClientParams) {
	c.ctx = connectionCtx
	c.reqID = params.ReqID
	c.prompt = params.Prompt
}

// AnalyzeImage 模拟图像分析
func (c *MockVLMClient) AnalyzeImage(connectionCtx context.Context, imageData []byte) (interfaces.VLMResponse, error) {
	// 模拟处理延迟
	select {
	case <-time.After(300 * time.Millisecond):
	case <-connectionCtx.Done():
		return interfaces.VLMResponse{
			Error: connectionCtx.Err(),
		}, connectionCtx.Err()
	}

	// 返回模拟的视觉描述
	description := fmt.Sprintf("图像分析结果：\n用户表情：微笑\n用户外观：穿着休闲装\n用户动作：坐着\n环境：室内办公环境\n图像大小：%d 字节", len(imageData))

	return interfaces.VLMResponse{
		Description: description,
		Error:       nil,
	}, nil
}

// ProviderName 返回 Provider 名称
func (c *MockVLMClient) ProviderName() string {
	return "mock"
}
