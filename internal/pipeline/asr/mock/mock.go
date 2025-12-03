package mock

import (
	"context"
	"time"

	"demo/internal/pipeline/interfaces"
)

// MockASRClient Mock 语音识别实现
type MockASRClient struct {
	reqCtx context.Context
	reqID  string
}

// NewMockASRClient 创建 Mock ASR Client
func NewMockASRClient() *MockASRClient {
	return &MockASRClient{}
}

// Init 初始化客户端
func (c *MockASRClient) Init(params interfaces.ASRClientParams) {
	c.reqCtx = params.ReqCtx
	c.reqID = params.ReqID
}

// SendAudio 模拟语音识别
func (c *MockASRClient) SendAudio(audio []byte) (string, error) {
	// 模拟处理延迟
	select {
	case <-time.After(100 * time.Millisecond):
	case <-c.reqCtx.Done():
		return "", c.reqCtx.Err()
	}

	// 返回模拟识别文本
	return "你好，这是测试语音", nil
}

// ProviderName 返回 Provider 名称
func (c *MockASRClient) ProviderName() string {
	return "mock"
}
