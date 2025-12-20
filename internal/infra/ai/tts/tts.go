package tts

import (
	"fmt"
	"log/slog"
	"os"

	"demo/internal/infra/ai/interfaces"
)

// Create 使用注册表创建 TTS 客户端
// 从环境变量 TTS_PROVIDER 读取 Provider 类型
func Create(registry *Registry, logger *slog.Logger) (interfaces.TTSClient, error) {
	providerType := os.Getenv("TTS_PROVIDER")
	if providerType == "" {
		providerType = "mock"
	}

	// 创建 BaseTTSClient
	baseClient, err := registry.Create(providerType, logger, "mock")
	if err != nil {
		return nil, fmt.Errorf("create TTS base client: %w", err)
	}
	logger.Info("TTS client created")
	// 包装成完整的 TTSClient
	return newTTSClientWrapper(newTTSClientWrapperParams{
		BaseTTSClient: baseClient,
		Logger:        logger,
		Name:          providerType,
	}), nil
}
