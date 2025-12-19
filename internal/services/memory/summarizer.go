package memory

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"demo/internal/pipeline/interfaces"

	"github.com/openai/openai-go"
)

// Summarizer 摘要生成器接口
// 参考 backend-ng/internal/grpc/services/realtime/memory/summarize.go
type Summarizer interface {
	Summarize(ctx context.Context, prompt string) (string, error)
}

// ErrNoSummaryGenerated 对话不值得总结
var ErrNoSummaryGenerated = errors.New("no summary generated")

// NotSummarizeValues 表示不需要总结的返回值
// 参考 backend-ng: 当 LLM 认为对话不值得总结时，会返回这些特殊值
var NotSummarizeValues = []string{
	"N/A",
	"<|NOT_SUMMARIZE|>",
}

// LLMSummarizer 基于 LLM 的摘要生成器
// 封装所有 LLM 相关的响应处理逻辑
type LLMSummarizer struct {
	llmClient interfaces.LLMClient
	logger    *slog.Logger
}

// NewLLMSummarizer 创建 LLM 摘要生成器
func NewLLMSummarizer(llmClient interfaces.LLMClient, logger *slog.Logger) *LLMSummarizer {
	return &LLMSummarizer{
		llmClient: llmClient,
		logger:    logger,
	}
}

// Summarize 生成摘要（同步等待完成）
// 参考 backend-ng/internal/grpc/services/realtime/memory/summarize.go:OpenAISummarizer.Summarize
func (s *LLMSummarizer) Summarize(ctx context.Context, prompt string) (string, error) {
	s.logger.DebugContext(ctx, "Starting summarization",
		slog.Int("prompt_len", len(prompt)))

	// 创建响应通道
	responseChan := make(chan interfaces.LLMResponse, 10)

	// 启动 LLM 调用（在 goroutine 中）
	// 注意：SendMessage 会在完成时关闭 channel
	s.llmClient.SendMessage(openai.UserMessage(prompt), responseChan)

	// 同步收集流式响应（阻塞直到 channel 关闭）
	var summary strings.Builder
	for resp := range responseChan {
		if resp.Error != nil {
			s.logger.ErrorContext(ctx, "Failed to summarize messages",
				slog.String("error", resp.Error.Error()))
			return "", resp.Error
		}
		summary.WriteString(resp.Message)
	}

	result := strings.TrimSpace(summary.String())

	// 检测是否不需要总结
	// 参考 backend-ng: 使用 lo.Contains + strings.ToUpper
	for _, notSummarizeValue := range NotSummarizeValues {
		if strings.EqualFold(result, notSummarizeValue) {
			s.logger.InfoContext(ctx, "Conversation is not necessary to summarize",
				slog.String("llm_response", result))
			return "", ErrNoSummaryGenerated
		}
	}

	s.logger.InfoContext(ctx, "Conversation summary generated",
		slog.String("summary", result),
		slog.Int("summary_len", len(result)))

	return result, nil
}
