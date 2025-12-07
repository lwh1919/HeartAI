package memory_test

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"demo/ent/enttest"
	memory_model "demo/internal/models/memory"
	"demo/internal/pipeline/interfaces"
	"demo/internal/services/memory"

	"github.com/openai/openai-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "github.com/lib/pq"
)

// TestMemoryIntegration 测试完整的记忆流程
func TestMemoryIntegration(t *testing.T) {
	client := enttest.Open(t, "postgres", "host=localhost port=5432 user=postgres dbname=test_demo password=password sslmode=disable")
	defer client.Close()

	ctx := context.Background()

	// 创建测试角色和用户
	character, err := client.Character.Create().
		SetName("测试角色").
		SetSystemPrompt("你是一个友好的AI助手。").
		SetLanguage("zh").
		SetDescription("测试用角色").
		SetScene([]string{"CHAT"}).
		SetBrain(map[string]any{"provider": "deepseek"}).
		SetVoice(map[string]any{"provider": "doubao"}).
		SetEar(map[string]any{"provider": "qwen"}).
		SetEye(map[string]any{"enabled": false}).
		Save(ctx)
	require.NoError(t, err)

	user, err := client.User.Create().SetName("测试用户").Save(ctx)
	require.NoError(t, err)

	characterID := character.ID
	userID := user.ID

	defer func() {
		client.MemoryBank.Delete().Exec(ctx)
		client.Character.DeleteOneID(characterID).Exec(ctx)
		client.User.DeleteOneID(userID).Exec(ctx)
	}()

	t.Logf("✅ Created test character: %s", character.Name)

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	memoryModel := memory_model.NewMemoryModel(client, logger)
	memoryService := memory.NewMemoryService(memoryModel, logger)

	llmClient := &MockLLMClient{
		messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage("你是一个友好的AI助手。"),
		},
	}

	t.Run("第一次会话 - 无记忆", func(t *testing.T) {
		llmClient.messages = append(llmClient.messages,
			openai.UserMessage("你好，我叫张三"),
			openai.AssistantMessage("你好张三！很高兴认识你。"),
			openai.UserMessage("我喜欢打篮球"),
			openai.AssistantMessage("打篮球是很好的运动！"),
		)

		err := memoryService.OnPipelineStop(ctx, characterID, userID, llmClient)
		require.NoError(t, err)

		memoryBank, err := memoryModel.GetMemory(ctx, memory_model.GetMemoryParams{
			CharacterID: characterID,
			UserID:      userID,
		})
		require.NoError(t, err)
		require.NotNil(t, memoryBank)

		t.Logf("✅ Last Round Summary: %s", memoryBank.SummaryLastRound)
		t.Logf("✅ Memory Summary: %s", memoryBank.SummaryMemories)
	})

	t.Run("第二次会话 - 使用记忆打招呼", func(t *testing.T) {
		clientTimezone := memory.GetCurrentTimezone()
		greetingPrompt, err := memoryService.GenerateGreetingPrompt(ctx, characterID, userID, clientTimezone)
		require.NoError(t, err)

		t.Logf("✅ Greeting Prompt:\n%s", greetingPrompt)
		assert.Contains(t, greetingPrompt, clientTimezone)
	})

	t.Run("第三次会话 - 记忆累积", func(t *testing.T) {
		llmClient.messages = []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage("你是一个友好的AI助手。"),
			openai.UserMessage("我今天去打了篮球"),
			openai.AssistantMessage("太好了！你之前说过你喜欢打篮球。"),
			openai.UserMessage("是的，我还认识了一个新朋友叫李四"),
			openai.AssistantMessage("认识新朋友很棒！"),
		}

		err := memoryService.OnPipelineStop(ctx, characterID, userID, llmClient)
		require.NoError(t, err)

		memoryBank, err := memoryModel.GetMemory(ctx, memory_model.GetMemoryParams{
			CharacterID: characterID,
			UserID:      userID,
		})
		require.NoError(t, err)

		t.Logf("✅ Updated Last Round Summary: %s", memoryBank.SummaryLastRound)
		t.Logf("✅ Updated Memory Summary: %s", memoryBank.SummaryMemories)
	})

	t.Run("构建系统提示词", func(t *testing.T) {
		basePrompt := "你是一个友好的AI助手。"
		clientTimezone := memory.GetCurrentTimezone()

		systemPrompt, err := memoryService.BuildSystemPrompt(ctx, basePrompt, characterID, userID, clientTimezone)
		require.NoError(t, err)

		t.Logf("✅ System Prompt:\n%s", systemPrompt)
		assert.Contains(t, systemPrompt, basePrompt)
		assert.Contains(t, systemPrompt, clientTimezone)
	})
}

// MockLLMClient 模拟 LLM 客户端
type MockLLMClient struct {
	messages []openai.ChatCompletionMessageParamUnion
}

func (m *MockLLMClient) Init(params interfaces.LLMClientParams) {}

func (m *MockLLMClient) AppendMessages(messages []openai.ChatCompletionMessageParamUnion) {
	m.messages = append(m.messages, messages...)
}

func (m *MockLLMClient) SendMessage(message openai.ChatCompletionMessageParamUnion, responseChan chan interfaces.LLMResponse) {
	// 模拟 LLM 返回摘要
	responseChan <- interfaces.LLMResponse{
		Message: "用户名叫张三，喜欢打篮球",
		Type:    interfaces.LLMResponseTypeComplete,
	}
	close(responseChan)
}

func (m *MockLLMClient) ProviderName() string {
	return "mock"
}

func (m *MockLLMClient) GetMessages() []openai.ChatCompletionMessageParamUnion {
	return m.messages
}

func (m *MockLLMClient) FilterMessages(filterFunc func(message openai.ChatCompletionMessageParamUnion, index int) bool) {
	filtered := []openai.ChatCompletionMessageParamUnion{}
	for i, msg := range m.messages {
		if filterFunc(msg, i) {
			filtered = append(filtered, msg)
		}
	}
	m.messages = filtered
}

// TestMemoryModelCRUD 测试 Memory Model 基础 CRUD 操作
func TestMemoryModelCRUD(t *testing.T) {
	client := enttest.Open(t, "postgres", "host=localhost port=5432 user=postgres dbname=test_demo password=password sslmode=disable")
	defer client.Close()

	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	memoryModel := memory_model.NewMemoryModel(client, logger)

	// 创建测试用的 Character 和 User
	character, err := client.Character.Create().
		SetName("测试角色CRUD").
		SetSystemPrompt("测试人设").
		SetLanguage("zh").
		SetDescription("CRUD测试用角色").
		SetScene([]string{"CHAT"}).
		SetBrain(map[string]any{"provider": "deepseek"}).
		SetVoice(map[string]any{"provider": "doubao"}).
		SetEar(map[string]any{"provider": "qwen"}).
		SetEye(map[string]any{"enabled": false}).
		Save(ctx)
	require.NoError(t, err)
	characterID := character.ID

	user, err := client.User.Create().SetName("测试用户CRUD").Save(ctx)
	require.NoError(t, err)
	userID := user.ID

	defer func() {
		client.MemoryBank.Delete().Exec(ctx)
		client.Character.DeleteOneID(characterID).Exec(ctx)
		client.User.DeleteOneID(userID).Exec(ctx)
	}()

	t.Run("Upsert - 创建新记忆", func(t *testing.T) {
		err := memoryModel.UpsertMemory(ctx, memory_model.UpsertMemoryParams{
			CharacterID:      characterID,
			UserID:           userID,
			Summary:          "用户名叫张三",
			LastRoundSummary: "初次见面",
		})
		require.NoError(t, err)

		memoryBank, err := memoryModel.GetMemory(ctx, memory_model.GetMemoryParams{
			CharacterID: characterID,
			UserID:      userID,
		})
		require.NoError(t, err)
		require.NotNil(t, memoryBank)

		assert.Equal(t, "用户名叫张三", memoryBank.SummaryMemories)
		assert.Equal(t, "初次见面", memoryBank.SummaryLastRound)
		t.Logf("✅ Created memory bank: %s", memoryBank.ID)
	})

	t.Run("Upsert - 更新已存在的记忆", func(t *testing.T) {
		err := memoryModel.UpsertMemory(ctx, memory_model.UpsertMemoryParams{
			CharacterID:      characterID,
			UserID:           userID,
			Summary:          "用户名叫张三，喜欢打篮球",
			LastRoundSummary: "聊了打篮球",
		})
		require.NoError(t, err)

		memoryBank, err := memoryModel.GetMemory(ctx, memory_model.GetMemoryParams{
			CharacterID: characterID,
			UserID:      userID,
		})
		require.NoError(t, err)

		assert.Equal(t, "用户名叫张三，喜欢打篮球", memoryBank.SummaryMemories)
		assert.Equal(t, "聊了打篮球", memoryBank.SummaryLastRound)
		t.Logf("✅ Updated memory bank")
	})

	t.Run("GetMemory - 获取不存在的记忆返回 nil", func(t *testing.T) {
		otherUser, err := client.User.Create().SetName("其他用户").Save(ctx)
		require.NoError(t, err)
		defer client.User.DeleteOneID(otherUser.ID).Exec(ctx)

		memoryBank, err := memoryModel.GetMemory(ctx, memory_model.GetMemoryParams{
			CharacterID: characterID,
			UserID:      otherUser.ID,
		})
		require.NoError(t, err)
		assert.Nil(t, memoryBank)
		t.Logf("✅ GetMemory returns nil for non-existent memory")
	})
}
