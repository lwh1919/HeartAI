package deepseek_test

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"demo/internal/infra/ai/interfaces"
	"demo/internal/infra/ai/llm/deepseek"
	"demo/pkg/config"

	"github.com/openai/openai-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	_ = config.LoadEnvFile("../../../../../.env")
}

// ========================================
// 单元测试（快速、无外部依赖）
// ========================================

// ========================================
// 集成测试（需要真实 API、较慢）
// ========================================

// TestDeepSeekLLMClient_Integration_Streaming 集成测试：流式对话
//
// 运行方式：
//
//	go test -v -run=Integration            # 只运行集成测试
//	go test -v -short                      # 跳过集成测试
func TestDeepSeekLLMClient_Integration_Streaming(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	// 检查配置
	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" || apiKey == "your_deepseek_api_key_here" {
		t.Fatalf("DEEPSEEK_API_KEY not configured")
	}

	// 创建客户端（无状态，无需初始化）
	client := deepseek.NewDeepSeekLLMClient(logger)
	require.NotNil(t, client)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 构建完整对话历史（包含 system prompt）
	messages := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage("You are a helpful assistant."),
		openai.UserMessage("Say 'Hello, World!' in Chinese."),
	}

	// 调用 LLM（无状态）
	responseChan := make(chan interfaces.LLMResponse)
	client.CreateChatCompletion(ctx, messages, responseChan)

	// 收集响应
	var fullResponse string
	var deltaCount int

	for response := range responseChan {
		require.NoError(t, response.Error)

		if response.Type == interfaces.LLMResponseTypeDelta {
			deltaCount++
			fullResponse += response.Message
		}
	}

	// 断言
	assert.Positive(t, deltaCount, "should receive multiple deltas")
	assert.NotEmpty(t, fullResponse, "should receive complete response")
	assert.Contains(t, fullResponse, "你好")

	t.Logf("✅ Received %d deltas, response: %s", deltaCount, fullResponse)
}

// TestDeepSeekLLMClient_Integration_MultiTurn 集成测试：多轮对话
// 注意：基建层无状态，调用者负责管理对话历史
func TestDeepSeekLLMClient_Integration_MultiTurn(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" {
		t.Fatalf("DEEPSEEK_API_KEY not configured")
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	client := deepseek.NewDeepSeekLLMClient(logger)

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	// ✅ 对话历史由调用者维护
	conversationHistory := []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage("You are a helpful assistant."),
	}

	// 第一轮
	turn1Messages := append(conversationHistory, openai.UserMessage("My name is Alice."))

	responseChan1 := make(chan interfaces.LLMResponse)
	client.CreateChatCompletion(ctx, turn1Messages, responseChan1)

	var response1 string
	for resp := range responseChan1 {
		require.NoError(t, resp.Error)
		response1 += resp.Message
	}

	// 更新历史（模拟领域层行为）
	conversationHistory = append(conversationHistory,
		openai.UserMessage("My name is Alice."),
		openai.AssistantMessage(response1),
	)

	// 第二轮（依赖上下文）
	turn2Messages := append(conversationHistory, openai.UserMessage("What is my name?"))

	responseChan2 := make(chan interfaces.LLMResponse)
	client.CreateChatCompletion(ctx, turn2Messages, responseChan2)

	var response2 string
	for resp := range responseChan2 {
		require.NoError(t, resp.Error)
		response2 += resp.Message
	}

	// 验证上下文保持
	assert.NotEmpty(t, response1)
	assert.NotEmpty(t, response2)
	assert.Contains(t, response2, "Alice")

	// 验证对话历史（由调用者维护）
	assert.Len(t, conversationHistory, 3, "should have system + user + assistant")

	t.Logf("✅ Multi-turn conversation: %s", response2)
}
