package asr

import (
	"fmt"
	"log/slog"
	"os"

	"demo/internal/pipeline/asr/mock"
	"demo/internal/pipeline/asr/qwen"
	"demo/internal/pipeline/interfaces"
)

// NewASRClient 创建 ASR 客户端（根据环境变量 ASR_PROVIDER 选择）
func NewASRClient(logger *slog.Logger) (interfaces.ASRClient, error) {
	providerType := os.Getenv("ASR_PROVIDER")
	if providerType == "" {
		providerType = "qwen" // 默认使用 Qwen
	}

	logger.Info("Creating ASR client",
		slog.String("provider", providerType))

	switch providerType {
	case "qwen":
		client := qwen.NewQwenASRClient(logger)
		return client, nil

	case "mock":
		client := mock.NewMockASRClient()
		return client, nil

	default:
		return nil, fmt.Errorf("unsupported ASR provider: %s", providerType)
	}
}
