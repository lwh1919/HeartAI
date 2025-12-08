package asr

import (
	"log/slog"
	"os"

	"demo/internal/pipeline/asr/mock"
	"demo/internal/pipeline/asr/qwen"
	"demo/internal/pipeline/interfaces"
)

// NewASRClient 创建 ASR 客户端
func NewASRClient(logger *slog.Logger) (interfaces.ASRClient, error) {
	providerType := os.Getenv("ASR_PROVIDER")
	logger.Info("Creating ASR client",
		slog.String("provider", providerType))

	switch providerType {
	case "qwen":
		client := qwen.NewQwenASRClient(logger)
		return client, nil
	default:
		return mock.NewMockASRClient(), nil
	}
}
