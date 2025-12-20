package qwen

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"demo/internal/infra/ai/interfaces"

	"demo/internal/infra/ai/vlm"

	"github.com/sashabaranov/go-openai"
)

// QwenVLMClient Qwen 视觉大模型客户端（完全无状态）
type QwenVLMClient struct {
	// ✅ 技术配置（允许）
	apiBaseURL string
	apiKey     string
	model      string
	logger     *slog.Logger

	// ✅ HTTP客户端（可复用，技术资源）
	client *openai.Client
}

const (
	vlmRequestTimeout = 30 * time.Second
	vlmMaxTokens      = 500
	vlmTemperature    = 0.7
)

// NewQwenVLMClient 创建 Qwen VL 客户端
func NewQwenVLMClient(logger *slog.Logger) (*QwenVLMClient, error) {
	apiBaseURL := os.Getenv("QWEN_VLM_API_URL")
	apiKey := os.Getenv("QWEN_API_KEY")
	model := os.Getenv("QWEN_VLM_MODEL")

	if apiBaseURL == "" || apiKey == "" || model == "" {
		return nil, fmt.Errorf("QWEN_VLM_API_URL, QWEN_API_KEY or QWEN_VLM_MODEL is empty")
	}

	config := openai.DefaultConfig(apiKey)
	config.BaseURL = apiBaseURL

	return &QwenVLMClient{
		apiBaseURL: apiBaseURL,
		apiKey:     apiKey,
		model:      model,
		logger:     logger,
		client:     openai.NewClientWithConfig(config),
	}, nil
}

// AnalyzeImage 分析图像（完全无状态）
// 每次调用传入 prompt，不保存任何状态
func (c *QwenVLMClient) AnalyzeImage(
	ctx context.Context,
	imageURL string,
	prompt string,
) (interfaces.VLMResponse, error) {
	requestCtx, cancel := context.WithTimeout(ctx, vlmRequestTimeout)
	defer cancel()

	startTime := time.Now()

	c.logger.InfoContext(requestCtx, "VLM analyzing image",
		slog.String("image_url", imageURL),
		slog.String("prompt", prompt),
		slog.String("model", c.model))

	completion, err := c.client.CreateChatCompletion(requestCtx, openai.ChatCompletionRequest{
		Model: c.model,
		Messages: []openai.ChatCompletionMessage{
			{
				Role: openai.ChatMessageRoleUser,
				MultiContent: []openai.ChatMessagePart{
					{
						Type: openai.ChatMessagePartTypeText,
						Text: prompt, // ← 使用传入的 prompt
					},
					{
						Type: openai.ChatMessagePartTypeImageURL,
						ImageURL: &openai.ChatMessageImageURL{
							URL: imageURL,
						},
					},
				},
			},
		},
		MaxTokens:   vlmMaxTokens,
		Temperature: vlmTemperature,
	})

	duration := time.Since(startTime)

	if err != nil {
		c.logger.ErrorContext(requestCtx, "VLM analysis failed",
			slog.String("error", err.Error()),
			slog.Int64("duration_ms", duration.Milliseconds()))

		return interfaces.VLMResponse{Error: err}, err
	}

	description := ""
	if len(completion.Choices) > 0 {
		description = completion.Choices[0].Message.Content
	}

	c.logger.InfoContext(requestCtx, "VLM analysis completed",
		slog.String("description", description),
		slog.Int64("duration_ms", duration.Milliseconds()))

	return interfaces.VLMResponse{Description: description}, nil
}

// ProviderName 返回 Provider 名称
func (c *QwenVLMClient) ProviderName() string {
	return c.model
}

// RegisterTo 注册到指定的注册表
func RegisterTo(registry *vlm.Registry) {
	registry.MustRegister("qwen", func(logger *slog.Logger) (interfaces.VLMClient, error) {
		return NewQwenVLMClient(logger)
	})
}
