package mock

import (
	"context"
	"fmt"
	"time"

	"demo/internal/pipeline/interfaces"
)

// MockLLMClient Mock 大语言模型实现
type MockLLMClient struct {
	interfaces.BaseLLMClient
	ctx   context.Context
	reqID string
}

// NewMockLLMClient 创建 Mock LLM Client
func NewMockLLMClient() *MockLLMClient {
	return &MockLLMClient{}
}

// Init 初始化客户端
func (c *MockLLMClient) Init(params interfaces.LLMClientParams) {
	c.ctx = params.Ctx
	c.reqID = params.ReqID

	// 添加系统提示词
	if params.SystemPrompt != "" {
		c.AppendMessage("system", params.SystemPrompt)
	}
}

// SendMessage 模拟 LLM 对话（流式响应）
func (c *MockLLMClient) SendMessage(message interfaces.Message, responseChan chan interfaces.LLMResponse) {
	go func() {
		defer close(responseChan)

		// 将用户消息添加到历史
		c.AppendMessages([]interfaces.Message{message})

		// 模拟的响应内容（分块发送）
		chunks := []string{
			"你好！",
			"我收到了",
			"你的消息：",
			fmt.Sprintf("'%s'。", message.Content),
			"这是一个",
			"模拟响应。",
		}

		var fullText string
		for _, chunk := range chunks {
			select {
			case <-c.ctx.Done():
				responseChan <- interfaces.LLMResponse{
					Error: c.ctx.Err(),
					Type:  interfaces.LLMResponseTypeDelta,
				}
				return
			case <-time.After(200 * time.Millisecond): // 模拟延迟
				fullText += chunk
				responseChan <- interfaces.LLMResponse{
					Message: chunk,
					Type:    interfaces.LLMResponseTypeDelta,
				}
			}
		}

		// 发送完成信号
		responseChan <- interfaces.LLMResponse{
			Message: fullText,
			Type:    interfaces.LLMResponseTypeComplete,
		}

		// 将助手响应添加到历史
		c.AppendMessage("assistant", fullText)
	}()
}

// ProviderName 返回 Provider 名称
func (c *MockLLMClient) ProviderName() string {
	return "mock"
}

// Messages 返回对话历史
func (c *MockLLMClient) Messages() []interfaces.Message {
	return c.GetMessages()
}

// AppendMessages 批量添加消息
func (c *MockLLMClient) AppendMessages(messages []interfaces.Message) {
	c.BaseLLMClient.AppendMessages(messages)
}

// FilterMessages 过滤消息
func (c *MockLLMClient) FilterMessages(filterFunc func(message interfaces.Message, index int) bool) {
	c.BaseLLMClient.FilterMessages(filterFunc)
}
