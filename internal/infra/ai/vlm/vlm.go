package vlm

import (
	"fmt"
	"log/slog"
	"os"

	"demo/internal/infra/ai/interfaces"
)

// Create 使用注册表创建 VLM 客户端
func Create(registry *Registry, logger *slog.Logger) (interfaces.VLMClient, error) {
	providerType := os.Getenv("VLM_PROVIDER")
	if providerType == "" {
		providerType = "mock"
	}

	client, err := registry.Create(providerType, logger, "mock")
	if err != nil {
		return nil, fmt.Errorf("create VLM client: %w", err)
	}

	logger.Info("VLM client created", slog.String("provider_name", client.ProviderName()))
	return client, nil
}
