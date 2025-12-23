package llm

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"demo/internal/infra/ai/interfaces"

	"github.com/openai/openai-go"
)

// Create 使用注册表创建 LLM 客户端
func Create(registry *Registry, logger *slog.Logger) (interfaces.LLMClient, error) {
	providerType := os.Getenv("LLM_PROVIDER")
	if providerType == "" {
		providerType = "mock"
	}

	client, err := registry.Create(providerType, logger, "mock")
	if err != nil {
		return nil, fmt.Errorf("create LLM client: %w", err)
	}

	logger.Info("LLM client created", slog.String("provider_name", client.ProviderName()))
	return client, nil
}

// CreateChatCompletionSync 同步调用 LLM 并返回完整响应
// 封装流式响应收集逻辑，适用于不需要流式展示的场景（如记忆摘要）
func CreateChatCompletionSync(
	ctx context.Context,
	llmClient interfaces.LLMClient,
	messages []openai.ChatCompletionMessageParamUnion,
) (string, error) {
	responseChan := make(chan interfaces.LLMResponse)
	go llmClient.CreateChatCompletion(ctx, messages, responseChan)

	var fullResponse strings.Builder
	for resp := range responseChan {
		if resp.Error != nil {
			return "", fmt.Errorf("LLM call failed: %w", resp.Error)
		}
		fullResponse.WriteString(resp.Message)
	}

	return strings.TrimSpace(fullResponse.String()), nil
}

// ExtractMessagesText 提取对话消息文本（用于摘要场景）
// 将 OpenAI 格式的消息转换为纯文本格式
func ExtractMessagesText(messages []openai.ChatCompletionMessageParamUnion) string {
	var builder strings.Builder
	for _, msg := range messages {
		if msg.OfUser != nil && msg.OfUser.Content.OfString.Valid() {
			builder.WriteString("User: " + msg.OfUser.Content.OfString.Value + "\n")
		} else if msg.OfAssistant != nil && msg.OfAssistant.Content.OfString.Valid() {
			builder.WriteString("Assistant: " + msg.OfAssistant.Content.OfString.Value + "\n")
		}
	}
	return builder.String()
}
