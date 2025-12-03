package llm

import (
	"fmt"
	"log/slog"
	"os"

	"demo/internal/pipeline/interfaces"
	"demo/internal/pipeline/llm/deepseek"
	"demo/internal/pipeline/llm/mock"
)

// NewLLMClient 创建 LLM 客户端（根据环境变量 LLM_PROVIDER 选择）
func NewLLMClient(logger *slog.Logger) (interfaces.LLMClient, error) {
	providerType := os.Getenv("LLM_PROVIDER")
	if providerType == "" {
		providerType = "deepseek" // 默认使用 DeepSeek
	}

	logger.Info("Creating LLM client",
		slog.String("provider", providerType))

	switch providerType {
	case "deepseek":
		return deepseek.NewDeepSeekLLMClient(logger), nil

	case "qwen":
		// TODO: 实现 Qwen LLM 客户端
		return nil, fmt.Errorf("qwen LLM provider not implemented yet")

	case "openai":
		// TODO: 实现 OpenAI LLM 客户端
		return nil, fmt.Errorf("openai LLM provider not implemented yet")

	case "mock":
		return mock.NewMockLLMClient(logger), nil

	default:
		return nil, fmt.Errorf("unsupported LLM provider: %s", providerType)
	}
}
