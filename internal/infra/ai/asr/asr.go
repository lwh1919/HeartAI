// internal/infra/ai/asr/asr.go
package asr

import (
	"fmt"
	"log/slog"
	"os"

	"demo/internal/infra/ai/interfaces"
)

// Create 使用注册表创建 ASR 客户端
// 从环境变量 ASR_PROVIDER 读取 Provider 类型
func Create(registry *Registry, logger *slog.Logger) (interfaces.ASRClient, error) {
	providerType := os.Getenv("ASR_PROVIDER")
	if providerType == "" {
		providerType = "mock"
	}

	client, err := registry.Create(providerType, logger, "mock")
	if err != nil {
		return nil, fmt.Errorf("create ASR client: %w", err)
	}

	logger.Info("ASR client created", slog.String("provider_name", client.ProviderName()))
	return client, nil
}
