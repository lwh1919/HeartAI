package llm

import (
	"context"
	"fmt"
	"testing"

	"demo/internal/infra/ai/interfaces"

	"github.com/openai/openai-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockLLMClient struct {
	response string
	err      error
}

func (m *mockLLMClient) CreateChatCompletion(
	ctx context.Context,
	messages []openai.ChatCompletionMessageParamUnion,
	responseChan chan interfaces.LLMResponse,
) {
	defer close(responseChan)
	if m.err != nil {
		responseChan <- interfaces.LLMResponse{Error: m.err}
		return
	}
	responseChan <- interfaces.LLMResponse{Message: m.response}
}

func (m *mockLLMClient) ProviderName() string {
	return "mock"
}

func TestCreateChatCompletionSync_Success(t *testing.T) {
	mock := &mockLLMClient{response: "Test response"}
	result, err := CreateChatCompletionSync(
		context.Background(),
		mock,
		[]openai.ChatCompletionMessageParamUnion{openai.UserMessage("test")},
	)
	require.NoError(t, err)
	assert.Equal(t, "Test response", result)
}

func TestCreateChatCompletionSync_Error(t *testing.T) {
	mock := &mockLLMClient{err: fmt.Errorf("test error")}
	result, err := CreateChatCompletionSync(
		context.Background(),
		mock,
		[]openai.ChatCompletionMessageParamUnion{openai.UserMessage("test")},
	)
	require.Error(t, err)
	assert.Empty(t, result)
	assert.Contains(t, err.Error(), "test error")
}

func TestExtractMessagesText(t *testing.T) {
	messages := []openai.ChatCompletionMessageParamUnion{
		openai.UserMessage("Hello"),
		openai.AssistantMessage("Hi there"),
	}
	result := ExtractMessagesText(messages)
	assert.Equal(t, "User: Hello\nAssistant: Hi there\n", result)
}

func TestExtractMessagesText_Empty(t *testing.T) {
	messages := []openai.ChatCompletionMessageParamUnion{}
	result := ExtractMessagesText(messages)
	assert.Empty(t, result)
}

func TestExtractMessagesText_OnlyUser(t *testing.T) {
	messages := []openai.ChatCompletionMessageParamUnion{
		openai.UserMessage("Test message"),
	}
	result := ExtractMessagesText(messages)
	assert.Equal(t, "User: Test message\n", result)
}

func TestExtractMessagesText_OnlyAssistant(t *testing.T) {
	messages := []openai.ChatCompletionMessageParamUnion{
		openai.AssistantMessage("Test response"),
	}
	result := ExtractMessagesText(messages)
	assert.Equal(t, "Assistant: Test response\n", result)
}

