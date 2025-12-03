package qwen

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"demo/internal/pipeline/interfaces"
	"demo/pkg/storage"

	"github.com/sashabaranov/go-openai"
)

// QwenVLMClient Qwen 视觉大模型客户端
type QwenVLMClient struct {
	ctx    context.Context
	reqID  string
	prompt string
	logger *slog.Logger

	apiBaseURL string
	apiKey     string
	model      string
	client     *openai.Client

	// COS 客户端（用于上传图片，优先使用 URL 模式）
	cosClient *storage.COSClient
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

	// 创建 OpenAI 兼容客户端
	config := openai.DefaultConfig(apiKey)
	config.BaseURL = apiBaseURL

	// 创建 COS 客户端（必须，用于上传图片获取 URL）
	cosClient, err := storage.NewCOSClient(logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create COS client: %w", err)
	}

	logger.Info("Creating QwenVLMClient",
		slog.String("api_base_url", apiBaseURL),
		slog.String("model", model))

	return &QwenVLMClient{
		apiBaseURL: apiBaseURL,
		apiKey:     apiKey,
		model:      model,
		logger:     logger,
		client:     openai.NewClientWithConfig(config),
		cosClient:  cosClient,
	}, nil
}

// Init 初始化客户端（每个请求调用一次）
func (c *QwenVLMClient) Init(params interfaces.VLMClientParams) {
	c.ctx = params.ReqCtx
	c.reqID = params.ReqID
	c.prompt = params.Prompt

	c.logger.DebugContext(c.ctx, "QwenVLMClient initialized",
		slog.String("req_id", c.reqID),
		slog.String("prompt", c.prompt))
}

// AnalyzeImage 分析图像并返回描述（HTTP 请求，无状态，可复用客户端）
func (c *QwenVLMClient) AnalyzeImage(imageData []byte) (interfaces.VLMResponse, error) {
	ctx, cancel := context.WithTimeout(c.ctx, vlmRequestTimeout)
	defer cancel()

	startTime := time.Now()

	// 1. 上传图像到 COS 获取 URL（Qwen3-VL 推荐使用 URL）
	imageURL, err := c.uploadImageToCOS(imageData)
	if err != nil {
		c.logger.ErrorContext(ctx, "Failed to upload image to COS",
			slog.String("req_id", c.reqID),
			slog.String("error", err.Error()))
		return interfaces.VLMResponse{Error: err}, err
	}

	c.logger.InfoContext(ctx, "VLM analyzing image",
		slog.String("req_id", c.reqID),
		slog.Int("image_size_bytes", len(imageData)),
		slog.String("image_url", imageURL),
		slog.String("model", c.model))

	// 2. 构造多模态消息
	completion, err := c.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
		Model: c.model,
		Messages: []openai.ChatCompletionMessage{
			{
				Role: openai.ChatMessageRoleUser,
				MultiContent: []openai.ChatMessagePart{
					{
						Type: openai.ChatMessagePartTypeText,
						Text: c.prompt,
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
		c.logger.ErrorContext(ctx, "VLM analysis failed",
			slog.String("req_id", c.reqID),
			slog.String("error", err.Error()),
			slog.Int64("duration_ms", duration.Milliseconds()))

		return interfaces.VLMResponse{Error: err}, err
	}

	// 3. 提取描述
	description := ""
	if len(completion.Choices) > 0 {
		description = completion.Choices[0].Message.Content
	}

	c.logger.InfoContext(ctx, "VLM analysis completed",
		slog.String("req_id", c.reqID),
		slog.String("description", description),
		slog.Int64("duration_ms", duration.Milliseconds()))

	return interfaces.VLMResponse{Description: description}, nil
}

// uploadImageToCOS 上传图像到 COS 并返回公网 URL
func (c *QwenVLMClient) uploadImageToCOS(imageData []byte) (string, error) {
	if c.cosClient == nil {
		return "", fmt.Errorf("COS client not initialized")
	}

	// 生成文件名（按日期分目录）
	fileName := fmt.Sprintf("vlm/%s/%s.jpg", time.Now().Format("2006-01-02"), c.reqID)

	// 上传到 COS
	imageURL, err := c.cosClient.UploadImage(c.ctx, imageData, fileName)
	if err != nil {
		return "", fmt.Errorf("upload to COS failed: %w", err)
	}

	c.logger.DebugContext(c.ctx, "Image uploaded to COS",
		slog.String("req_id", c.reqID),
		slog.String("url", imageURL))

	return imageURL, nil
}

// ProviderName 返回 Provider 名称
func (c *QwenVLMClient) ProviderName() string {
	return c.model
}
