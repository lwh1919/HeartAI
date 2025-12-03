package tts

import (
	"log/slog"

	"demo/internal/pipeline/interfaces"
	"demo/internal/pipeline/tts/doubao"
	"demo/internal/pipeline/tts/mock"
)

// NewTTSClientFromProviderParams TTS 客户端工厂创建参数
type NewTTSClientFromProviderParams struct {
	ProviderType string
	Logger       *slog.Logger
}

// NewTTSClientFromProvider 根据 ProviderType 创建 TTS 客户端实例（工厂函数）
func NewTTSClientFromProvider(params NewTTSClientFromProviderParams) (*TTSClient, error) {
	var baseTTSClient interfaces.BaseTTSClient
	var providerName string

	switch params.ProviderType {
	case "doubao":
		baseTTSClient = doubao.NewDoubaoTTSClient()
		providerName = "doubao"
	case "mock":
		baseTTSClient = mock.NewMockTTSClient()
		providerName = "mock"
	default:
		params.Logger.Warn("Unsupported TTS provider type, using mock client",
			slog.String("provider_type", params.ProviderType))
		baseTTSClient = mock.NewMockTTSClient()
		providerName = "mock"
	}

	return NewTTSClient(NewTTSClientParams{
		BaseTTSClient: baseTTSClient,
		Logger:        params.Logger,
		Name:          providerName,
	}), nil
}
