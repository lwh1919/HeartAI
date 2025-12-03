package llm

import (
	"log/slog"
	"os"

	"demo/internal/pipeline/interfaces"
	"demo/internal/pipeline/llm/deepseek"
	"demo/internal/pipeline/llm/mock"
)

// NewLLMClient 创建 LLM 客户端（根据环境变量 LLM_PROVIDER 选择）
func NewLLMClient(logger *slog.Logger) (interfaces.LLMClient, error) {
	providerType := os.Getenv("LLM_PROVIDER")

	logger.Info("Creating LLM client",
		slog.String("provider", providerType))

	switch providerType {
	case "deepseek":
		return deepseek.NewDeepSeekLLMClient(logger), nil
	default:
		return mock.NewMockLLMClient(logger), nil
	}
}
