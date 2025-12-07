package deepseek_test

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"demo/internal/config"
	"demo/internal/pipeline/interfaces"
	"demo/internal/pipeline/llm/deepseek"

	"github.com/openai/openai-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	// 加载 .env 文件
	_ = config.LoadEnvFile("../../../../.env")
}

// TestDeepSeekLLMClient_Streaming 测试流式对话
func TestDeepSeekLLMClient_Streaming(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	// 检查 API Key
	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" || apiKey == "your_deepseek_api_key_here" {
		t.Skip("DEEPSEEK_API_KEY not configured")
		return
	}

	// 创建客户端
	client := deepseek.NewDeepSeekLLMClient(logger)
	require.NotNil(t, client)

	// 初始化
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	client.Init(interfaces.LLMClientParams{
		Ctx:          ctx,
		SystemPrompt: "You are a helpful assistant.",
		ReqID:        "test-llm-1",
	})

	// 发送消息
	responseChan := make(chan interfaces.LLMResponse)
	testMessage := openai.UserMessage("Say 'Hello, World!' in Chinese.")

	client.SendMessage(testMessage, responseChan)

	// 收集响应
	var deltaCount int
	var fullResponse string

	for response := range responseChan {
		if response.Error != nil {
			t.Fatalf("Unexpected error: %v", response.Error)
		}

		if response.Type == interfaces.LLMResponseTypeDelta {
			deltaCount++
			fullResponse += response.Message
			t.Logf("Delta #%d: %s", deltaCount, response.Message)
		}
	}

	// 验证
	assert.Positive(t, deltaCount, "Should receive multiple delta updates")
	assert.NotEmpty(t, fullResponse, "Should receive complete response")
	t.Logf("✅ Full response: %s", fullResponse)

	// 验证历史
	messages := client.GetMessages()
	require.Len(t, messages, 3, "Should have system + user + assistant messages")
}

// TestDeepSeekLLMClient_Interrupt 测试打断功能
func TestDeepSeekLLMClient_Interrupt(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" || apiKey == "your_deepseek_api_key_here" {
		t.Skip("DEEPSEEK_API_KEY not configured")
		return
	}

	client := deepseek.NewDeepSeekLLMClient(logger)

	ctx, cancel := context.WithCancel(context.Background())

	client.Init(interfaces.LLMClientParams{
		Ctx:          ctx,
		SystemPrompt: "You are a helpful assistant.",
		ReqID:        "test-interrupt",
	})

	responseChan := make(chan interfaces.LLMResponse)
	testMessage := openai.UserMessage("Write a long story about a cat.")

	client.SendMessage(testMessage, responseChan)

	// 接收几个响应后取消
	var responses []interfaces.LLMResponse
	for i := 0; i < 3; i++ {
		select {
		case resp := <-responseChan:
			responses = append(responses, resp)
		case <-time.After(5 * time.Second):
			t.Fatal("Timeout waiting for response")
		}
	}

	// 取消上下文
	cancel()

	// 继续接收直到 channel 关闭
	var gotError bool
	for response := range responseChan {
		responses = append(responses, response)
		if response.Error != nil {
			gotError = true
			t.Logf("Got expected error: %v", response.Error)
		}
	}

	assert.True(t, gotError, "Should receive context cancellation error")
	t.Logf("✅ Received %d responses before interrupt", len(responses))
}

// TestDeepSeekLLMClient_MultiTurn 测试多轮对话
func TestDeepSeekLLMClient_MultiTurn(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" || apiKey == "your_deepseek_api_key_here" {
		t.Skip("DEEPSEEK_API_KEY not configured")
		return
	}

	client := deepseek.NewDeepSeekLLMClient(logger)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	client.Init(interfaces.LLMClientParams{
		Ctx:          ctx,
		SystemPrompt: "You are a helpful assistant.",
		ReqID:        "test-multi-turn",
	})

	// 第一轮对话
	t.Log("Turn 1: Ask about capital")
	responseChan1 := make(chan interfaces.LLMResponse)
	client.SendMessage(openai.UserMessage("我叫泥蝶。你呢"), responseChan1)

	var response1 string
	for resp := range responseChan1 {
		require.NoError(t, resp.Error)
		response1 += resp.Message
	}
	t.Logf("Response 1: %s", response1)

	// 第二轮对话（依赖第一轮上下文）
	t.Log("Turn 2: Follow-up question")
	responseChan2 := make(chan interfaces.LLMResponse)
	client.SendMessage(openai.UserMessage("你觉得我姓什么?"), responseChan2)

	var response2 string
	for resp := range responseChan2 {
		require.NoError(t, resp.Error)
		response2 += resp.Message
	}
	t.Logf("Response 2: %s", response2)

	// 验证历史
	messages := client.GetMessages()
	assert.Len(t, messages, 5, "Should have system + 2*(user + assistant)")
	t.Logf("✅ Multi-turn conversation completed")
}

// TestDeepSeekLLMClient_ReasonerMode 测试思考模式（deepseek-reasoner）
func TestDeepSeekLLMClient_ReasonerMode(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	apiKey := os.Getenv("DEEPSEEK_API_KEY")
	if apiKey == "" || apiKey == "your_deepseek_api_key_here" {
		t.Skip("DEEPSEEK_API_KEY not configured")
		return
	}

	// 临时切换为 reasoner 模型
	originalModel := os.Getenv("DEEPSEEK_MODEL")
	os.Setenv("DEEPSEEK_MODEL", "deepseek-reasoner")
	defer os.Setenv("DEEPSEEK_MODEL", originalModel)

	client := deepseek.NewDeepSeekLLMClient(logger)
	require.NotNil(t, client)

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	client.Init(interfaces.LLMClientParams{
		Ctx:          ctx,
		SystemPrompt: "You are a helpful assistant.",
		ReqID:        "test-reasoner",
	})

	// 发送需要深度思考的问题
	responseChan := make(chan interfaces.LLMResponse)
	testMessage := openai.UserMessage("9.11 and 9.8, which is greater?")

	client.SendMessage(testMessage, responseChan)

	// 收集响应（只收集最终答案，忽略思考过程）
	var fullResponse string

	for response := range responseChan {
		if response.Error != nil {
			t.Fatalf("Unexpected error: %v", response.Error)
		}

		if response.Type == interfaces.LLMResponseTypeDelta {
			fullResponse += response.Message
			t.Logf("Delta: %s", response.Message)
		}
	}

	// 验证
	assert.NotEmpty(t, fullResponse, "Should receive final answer")
	assert.Contains(t, fullResponse, "9.11", "Answer should mention 9.11")
	t.Logf("✅ Reasoner answer (without reasoning process): %s", fullResponse)
}

// TestDeepSeekLLMClient_InterfaceImplementation 测试接口实现
func TestDeepSeekLLMClient_InterfaceImplementation(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	client := deepseek.NewDeepSeekLLMClient(logger)

	// 编译时接口检查
	var _ interfaces.LLMClient = client
}
