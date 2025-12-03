package mock

import (
	"context"
	"fmt"
	"time"

	"demo/internal/pipeline/interfaces"
)

// MockLLMProvider Mock 大语言模型实现
type MockLLMProvider struct {
	interfaces.BaseLLMProvider
}

// NewMockLLMProvider 创建 Mock LLM Provider
func NewMockLLMProvider() interfaces.LLMProvider {
	return &MockLLMProvider{
		BaseLLMProvider: interfaces.BaseLLMProvider{},
	}
}

// Chat 模拟 LLM 对话（流式响应）
func (p *MockLLMProvider) Chat(ctx context.Context, userInput string) (<-chan string, error) {
	// TODO: 实现真实的 LLM 逻辑
	// 这里返回模拟的流式响应

	// 将用户消息添加到历史
	p.AppendMessage("user", userInput)

	// 创建响应 channel
	responseChan := make(chan string, 10)

	// 启动 goroutine 发送流式响应
	go func() {
		defer close(responseChan)

		// 模拟的响应内容（分块发送）
		response := fmt.Sprintf("你好！我收到了你的消息：'%s'。这是一个模拟响应。", userInput)
		chunks := []string{
			"你好！",
			"我收到了",
			"你的消息：",
			fmt.Sprintf("'%s'。", userInput),
			"这是一个",
			"模拟响应。",
		}

		for _, chunk := range chunks {
			select {
			case <-ctx.Done():
				return
			case <-time.After(200 * time.Millisecond): // 模拟延迟
				select {
				case responseChan <- chunk:
				case <-ctx.Done():
					return
				}
			}
		}

		// 将助手响应添加到历史
		p.AppendMessage("assistant", response)
	}()

	return responseChan, nil
}

