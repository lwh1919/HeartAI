package tts

import (
	"fmt"
	"log/slog"
	"os"

	"demo/internal/pipeline/interfaces"
	"demo/internal/pipeline/tts/doubao"
	"demo/internal/pipeline/tts/mock"
)

//TODO 目前tts只是对象复用，后续应该做成真正的连接级别复用

// NewTTSClient 创建 TTS 客户端（根据环境变量 TTS_PROVIDER 选择）
func NewTTSClient(logger *slog.Logger) (interfaces.TTSClient, error) {
	providerType := os.Getenv("TTS_PROVIDER")
	if providerType == "" {
		providerType = "doubao" // 默认使用 Doubao
	}

	logger.Info("Creating TTS client",
		slog.String("provider", providerType))

	var baseTTSClient interfaces.BaseTTSClient

	switch providerType {
	case "doubao":
		baseTTSClient = doubao.NewDoubaoTTSClient()
	case "mock":
		baseTTSClient = mock.NewMockTTSClient()
	default:
		return nil, fmt.Errorf("unsupported TTS provider: %s", providerType)
	}

	return newTTSClientWrapper(newTTSClientWrapperParams{
		BaseTTSClient: baseTTSClient,
		Logger:        logger,
		Name:          providerType,
	}), nil
}
