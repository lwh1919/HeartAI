package vlm

import (
	"log/slog"
	"os"

	"demo/internal/pipeline/interfaces"
	"demo/internal/pipeline/vlm/mock"
	"demo/internal/pipeline/vlm/qwen"
)

// NewVLMClient 根据 VLM_PROVIDER 环境变量创建 VLM 客户端实例
func NewVLMClient(logger *slog.Logger) (interfaces.VLMClient, error) {
	providerType := os.Getenv("VLM_PROVIDER")

	logger.Info("Creating VLM client",
		slog.String("provider", providerType))

	switch providerType {
	case "qwen":
		return qwen.NewQwenVLMClient(logger)
	case "mock":
		return mock.NewMockVLMClient(), nil
	default:
		logger.Warn("Unsupported VLM provider type, using mock client",
			slog.String("provider_type", providerType))
		return mock.NewMockVLMClient(), nil
	}
}
