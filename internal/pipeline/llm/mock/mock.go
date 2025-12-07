package mock

import (
	"context"
	"demo/internal/pipeline/interfaces"
	"log/slog"
	"time"

	"github.com/openai/openai-go"
)

// MockLLMClient Mock LLM 实现（有状态）
type MockLLMClient struct {
	ctx      context.Context
	reqID    string
	logger   *slog.Logger
	messages []openai.ChatCompletionMessageParamUnion
}

// NewMockLLMClient 创建 Mock LLM Client
func NewMockLLMClient(logger *slog.Logger) *MockLLMClient {
	return &MockLLMClient{
		logger:   logger,
		messages: []openai.ChatCompletionMessageParamUnion{},
	}
}

// Init 初始化客户端
func (c *MockLLMClient) Init(params interfaces.LLMClientParams) {
	c.ctx = params.Ctx
	c.reqID = params.ReqID

	// 添加 system prompt
	c.messages = append(c.messages, openai.SystemMessage(params.SystemPrompt))
}

// SendMessage 模拟流式响应
func (c *MockLLMClient) SendMessage(
	message openai.ChatCompletionMessageParamUnion,
	responseChan chan interfaces.LLMResponse,
) {
	go func() {
		defer close(responseChan)

		// 模拟延迟
		time.Sleep(100 * time.Millisecond)

		// 检查打断
		select {
		case <-c.ctx.Done():
			responseChan <- interfaces.LLMResponse{Error: c.ctx.Err()}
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

		// 保存到历史
		c.messages = append(c.messages,
			message,
			openai.AssistantMessage(mockResponse),
		)
	}()
}

// AppendMessages 批量添加消息
func (c *MockLLMClient) AppendMessages(messages []openai.ChatCompletionMessageParamUnion) {
	c.messages = append(c.messages, messages...)
}

// GetMessages 返回历史
func (c *MockLLMClient) GetMessages() []openai.ChatCompletionMessageParamUnion {
	return c.messages
}

// FilterMessages 过滤消息
func (c *MockLLMClient) FilterMessages(
	filterFunc func(message openai.ChatCompletionMessageParamUnion, index int) bool,
) {
	filtered := make([]openai.ChatCompletionMessageParamUnion, 0, len(c.messages))
	for i, msg := range c.messages {
		if filterFunc(msg, i) {
			filtered = append(filtered, msg)
		}
	}
	c.messages = filtered
}

// ProviderName 返回名称
func (c *MockLLMClient) ProviderName() string {
	return "mock"
}
