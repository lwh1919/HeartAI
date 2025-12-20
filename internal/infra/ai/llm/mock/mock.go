package mock

import (
	"context"
	"demo/internal/infra/ai/interfaces"
	"log/slog"
	"time"

	"demo/internal/infra/ai/llm"

	"github.com/openai/openai-go"
)

// MockLLMClient Mock LLM 实现（完全无状态）
type MockLLMClient struct {
	logger *slog.Logger
}

// NewMockLLMClient 创建 Mock LLM Client
func NewMockLLMClient(logger *slog.Logger) *MockLLMClient {
	return &MockLLMClient{
		logger: logger,
	}
}

// CreateChatCompletion 创建对话（完全无状态）
func (c *MockLLMClient) CreateChatCompletion(
	ctx context.Context,
	messages []openai.ChatCompletionMessageParamUnion,
	responseChan chan interfaces.LLMResponse,
) {
	c.logger.Debug("Mock: Creating chat completion",
		slog.Int("message_count", len(messages)))

	go func() {
		defer close(responseChan)

		// 模拟延迟
		time.Sleep(100 * time.Millisecond)

		// 检查打断
		select {
		case <-ctx.Done():
			responseChan <- interfaces.LLMResponse{Error: ctx.Err()}
			return
		default:
		}

		// 模拟流式输出
		mockResponse := "这是模拟的 LLM 响应。"
		for _, char := range mockResponse {
			responseChan <- interfaces.LLMResponse{
				Message: string(char),
				Type:    interfaces.LLMResponseTypeDelta,
			}
			time.Sleep(50 * time.Millisecond)
		}
	}()
}

// ProviderName 返回名称
func (c *MockLLMClient) ProviderName() string {
	return "mock"
}

// RegisterTo 注册到指定的注册表
func RegisterTo(registry *llm.Registry) {
	registry.MustRegister("mock", func(logger *slog.Logger) (interfaces.LLMClient, error) {
		return NewMockLLMClient(logger), nil
	})
}
