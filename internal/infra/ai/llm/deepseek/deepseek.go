package deepseek

import (
	"context"
	"log/slog"

	"demo/internal/infra/ai/interfaces"
	"demo/pkg/config"

	"demo/internal/infra/ai/llm"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
)

// DeepSeekLLMClient DeepSeek LLM 客户端（完全无状态）
// 只保留技术配置，不保存业务状态
type DeepSeekLLMClient struct {
	// ✅ 技术配置（允许）
	apiURL string
	apiKey string
	model  string
	logger *slog.Logger

	// ✅ HTTP客户端（可复用，技术资源）
	client *openai.Client
}

// NewDeepSeekLLMClient 创建 DeepSeek LLM 客户端（从环境变量读取配置）
// 使用统一的 config 包读取环境变量
func NewDeepSeekLLMClient(logger *slog.Logger) *DeepSeekLLMClient {
	apiURL := config.GetEnv("DEEPSEEK_API_URL", "")
	apiKey := config.GetEnv("DEEPSEEK_API_KEY", "")
	model := config.GetEnv("DEEPSEEK_MODEL", "deepseek-chat")

	// 创建可复用的HTTP客户端
	client := openai.NewClient(
		option.WithAPIKey(apiKey),
		option.WithBaseURL(apiURL),
	)

	return &DeepSeekLLMClient{
		apiURL: apiURL,
		apiKey: apiKey,
		model:  model,
		logger: logger,
		client: &client,
	}
}

// CreateChatCompletion 创建对话（完全无状态）
// 每次调用传入完整对话历史，不保存任何状态
func (c *DeepSeekLLMClient) CreateChatCompletion(
	ctx context.Context,
	messages []openai.ChatCompletionMessageParamUnion,
	responseChan chan interfaces.LLMResponse,
) {
	c.logger.Debug("Creating chat completion",
		slog.Int("message_count", len(messages)))

	go func() {
		defer close(responseChan)

		// 直接使用传入的 messages，不保存
		stream := c.client.Chat.Completions.NewStreaming(ctx, openai.ChatCompletionNewParams{
			Messages:    messages, // ← 调用者传入，不保存
			Model:       openai.ChatModel(c.model),
			MaxTokens:   openai.Int(4000),
			Temperature: openai.Float(0.7),
		})

		// 检查初始错误
		if err := stream.Err(); err != nil {
			c.logger.Error("Stream creation failed",
				slog.String("error", err.Error()))

			responseChan <- interfaces.LLMResponse{Error: err}
			return
		}

		// 流式读取响应
		for stream.Next() {
			// 检查是否被打断
			select {
			case <-ctx.Done():
				responseChan <- interfaces.LLMResponse{
					Error: ctx.Err(),
				}
				return
			default:
			}

			chunk := stream.Current()

			// 思考模式：只发送最终答案（content），忽略思考过程（reasoning_content）
			if len(chunk.Choices) > 0 {
				deltaContent := chunk.Choices[0].Delta.Content

				// 只发送非空的 content（最终答案）
				if deltaContent != "" {
					responseChan <- interfaces.LLMResponse{
						Message: deltaContent,
						Type:    interfaces.LLMResponseTypeDelta,
					}
				}
			}
		}

		// 检查流错误
		if err := stream.Err(); err != nil {
			c.logger.Error("Stream error",
				slog.String("error", err.Error()))

			responseChan <- interfaces.LLMResponse{Error: err}
			return
		}
	}()
}

// ProviderName 返回 Provider 名称
func (c *DeepSeekLLMClient) ProviderName() string {
	return c.model
}

// RegisterTo 注册到指定的注册表
func RegisterTo(registry *llm.Registry) {
	registry.MustRegister("deepseek", func(logger *slog.Logger) (interfaces.LLMClient, error) {
		return NewDeepSeekLLMClient(logger), nil
	})
}
