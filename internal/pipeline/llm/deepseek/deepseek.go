package deepseek

import (
	"context"
	"log/slog"
	"os"
	"sync"

	"demo/internal/pipeline/interfaces"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
	"github.com/samber/lo"
)

// DeepSeekLLMClient DeepSeek LLM 客户端（有状态，维护对话历史）
type DeepSeekLLMClient struct {
	ctx    context.Context
	reqID  string
	logger *slog.Logger

	apiURL         string
	apiKey         string
	model          string
	enableThinking bool // 是否启用思考模式

	client *openai.Client

	mu       sync.RWMutex // 保护对话历史（读写锁，读多写少）
	messages []openai.ChatCompletionMessageParamUnion
}

// NewDeepSeekLLMClient 创建 DeepSeek LLM 客户端（从环境变量读取配置）
func NewDeepSeekLLMClient(logger *slog.Logger) *DeepSeekLLMClient {
	return &DeepSeekLLMClient{
		apiURL: os.Getenv("DEEPSEEK_API_URL"),
		apiKey: os.Getenv("DEEPSEEK_API_KEY"),
		model:  getEnvOrDefault("DEEPSEEK_MODEL", "deepseek-chat"),
		logger: logger,
	}
}

// Init 初始化客户端（每个连接调用一次）
func (c *DeepSeekLLMClient) Init(params interfaces.LLMClientParams) {
	c.ctx = params.Ctx
	c.reqID = params.ReqID

	// 创建 OpenAI 客户端
	client := openai.NewClient(
		option.WithAPIKey(c.apiKey),
		option.WithBaseURL(c.apiURL),
	)
	c.client = &client

	// 初始化对话历史（添加 system prompt）
	c.messages = []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(params.SystemPrompt),
	}

	c.logger.Info("LLM client initialized",
		slog.String("req_id", c.reqID),
		slog.String("model", c.model),
		slog.String("system_prompt", params.SystemPrompt))
}

// SendMessage 发送消息并获取流式响应
func (c *DeepSeekLLMClient) SendMessage(
	message openai.ChatCompletionMessageParamUnion,
	responseChan chan interfaces.LLMResponse,
) {
	// 创建对话历史的副本（避免竞态条件）
	c.mu.RLock()
	conversationHistory := append(c.messages, message) //nolint:gocritic
	c.mu.RUnlock()

	c.logger.Debug("Sending message to LLM",
		slog.String("req_id", c.reqID),
		slog.Int("history_length", len(conversationHistory)))

	go func() {
		defer close(responseChan)

		// 构建请求参数
		params := openai.ChatCompletionNewParams{
			Messages:    conversationHistory,
			Model:       openai.ChatModel(c.model),
			MaxTokens:   openai.Int(4000),
			Temperature: openai.Float(0.7),
		}

		// 如果启用思考模式，添加 thinking 参数
		if c.enableThinking {
			// 注意：OpenAI SDK 不直接支持 thinking 参数，需要通过 extra_body
			// 但 Go SDK 的 extra_body 支持有限，所以使用 deepseek-reasoner 模型
			c.logger.Debug("Thinking mode enabled",
				slog.String("req_id", c.reqID),
				slog.String("model", c.model))
		}

		// 创建流式请求
		stream := c.client.Chat.Completions.NewStreaming(c.ctx, params)

		// 累积完整响应
		acc := openai.ChatCompletionAccumulator{}

		// 检查初始错误
		if err := stream.Err(); err != nil {
			c.logger.Error("Stream creation failed",
				slog.String("req_id", c.reqID),
				slog.String("error", err.Error()))

			responseChan <- interfaces.LLMResponse{Error: err}
			return
		}

		// 流式读取响应
		for stream.Next() {
			// 检查是否被打断
			select {
			case <-c.ctx.Done():
				responseChan <- interfaces.LLMResponse{
					Error: c.ctx.Err(),
				}
				return
			default:
			}

			chunk := stream.Current()
			acc.AddChunk(chunk)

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

				// 忽略 reasoning_content（思考过程）
				// DeepSeek Reasoner 会先输出 reasoning_content，然后输出 content
				// 我们只关心 content
			}
		}

		// 检查流错误
		if err := stream.Err(); err != nil {
			c.logger.Error("Stream error",
				slog.String("req_id", c.reqID),
				slog.String("error", err.Error()))

			responseChan <- interfaces.LLMResponse{Error: err}
			return
		}

		// 保存对话历史（线程安全）
		if len(acc.Choices) > 0 {
			fullResponse := acc.Choices[0].Message.Content
			assistantMessage := openai.AssistantMessage(fullResponse)

			c.mu.Lock()
			c.messages = append(c.messages, message, assistantMessage)
			c.mu.Unlock()

			c.logger.Info("LLM response completed",
				slog.String("req_id", c.reqID),
				slog.Int("response_length", len(fullResponse)))
		}
	}()
}

// AppendMessages 批量添加消息到历史
func (c *DeepSeekLLMClient) AppendMessages(messages []openai.ChatCompletionMessageParamUnion) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.messages = append(c.messages, messages...)

	c.logger.Debug("Appended messages to history",
		slog.String("req_id", c.reqID),
		slog.Int("count", len(messages)))
}

// Messages 返回当前对话历史（线程安全）
func (c *DeepSeekLLMClient) Messages() []openai.ChatCompletionMessageParamUnion {
	c.mu.RLock()
	defer c.mu.RUnlock()

	return c.messages
}

// FilterMessages 过滤消息历史（用于控制上下文长度）
func (c *DeepSeekLLMClient) FilterMessages(
	filterFunc func(message openai.ChatCompletionMessageParamUnion, index int) bool,
) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.messages = lo.Filter(c.messages, filterFunc)

	c.logger.Debug("Filtered messages",
		slog.String("req_id", c.reqID),
		slog.Int("remaining", len(c.messages)))
}

// ProviderName 返回 Provider 名称
func (c *DeepSeekLLMClient) ProviderName() string {
	return c.model
}

// getEnvOrDefault 获取环境变量，如果不存在则返回默认值
func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
