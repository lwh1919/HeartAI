package llm

import (
	"fmt"
	"log/slog"
	"os"

	"demo/internal/infra/ai/interfaces"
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
