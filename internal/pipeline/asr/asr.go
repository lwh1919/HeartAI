package asr

import (
	"fmt"
	"log/slog"

	"demo/internal/pipeline/asr/mock"
	"demo/internal/pipeline/asr/qwen"
	"demo/internal/pipeline/interfaces"
)

// NewASRClientParams 创建 ASR 客户端的参数
type NewASRClientParams struct {
	ProviderType string       // Provider 类型: "qwen", "mock" 等
	Logger       *slog.Logger // 日志记录器
}

// NewASRClient 根据 ProviderType 创建对应的 ASR 客户端
// 参考 backend-ng/internal/pipeline/asr/asr.go 的工厂模式
func NewASRClient(params NewASRClientParams) (interfaces.ASRClient, error) {
	providerType := params.ProviderType
	if providerType == "" {
		params.Logger.Warn("ASR provider type not specified, fallback to mock")
		providerType = "mock"
	}

	switch providerType {
	case "qwen":
		client := qwen.NewQwenASRClient(params.Logger)
		if client == nil {
			return nil, fmt.Errorf("failed to create Qwen ASR client: check QWEN_API_KEY configuration")
		}

		params.Logger.Info("Qwen ASR client created")
		return client, nil

	case "mock":
		client := mock.NewMockASRClient()
		params.Logger.Info("Mock ASR client created")
		return client, nil

	default:
		params.Logger.Warn("Unknown ASR provider type, fallback to mock",
			slog.String("type", providerType))

		client := mock.NewMockASRClient()
		return client, nil
	}
}
