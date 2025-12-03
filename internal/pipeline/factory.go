package pipeline

import (
	"fmt"
	"log/slog"

	"demo/internal/pipeline/asr"
	"demo/internal/pipeline/interfaces"
	llmMock "demo/internal/pipeline/llm/mock"
	ttsMock "demo/internal/pipeline/tts/mock"
	vlmMock "demo/internal/pipeline/vlm/mock"
)

// ClientFactory 创建和管理 AI 客户端（连接级别）
type ClientFactory struct {
	logger *slog.Logger

	// 缓存的客户端实例（连接期间复用）
	asrClient interfaces.ASRClient
	llmClient interfaces.LLMClient
	ttsClient interfaces.TTSClient
	vlmClient interfaces.VLMClient
}

// NewClientFactory 创建客户端工厂
func NewClientFactory(logger *slog.Logger, providerType string) (*ClientFactory, error) {
	factory := &ClientFactory{
		logger: logger,
	}

	// 使用工厂模式创建 ASR 客户端
	asrClient, err := asr.NewASRClient(asr.NewASRClientParams{
		ProviderType: providerType,
		Logger:       logger,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create ASR client: %w", err)
	}
	factory.asrClient = asrClient

	// TODO: 使用工厂模式创建 LLM 客户端
	// llmClient, err := llm.NewLLMClient(llm.NewLLMClientParams{...})
	factory.llmClient = llmMock.NewMockLLMClient()

	// TODO: 使用工厂模式创建 TTS 客户端
	// ttsClient, err := tts.NewTTSClient(tts.NewTTSClientParams{...})
	factory.ttsClient = ttsMock.NewMockTTSClient()

	// TODO: 使用工厂模式创建 VLM 客户端
	// vlmClient, err := vlm.NewVLMClient(vlm.NewVLMClientParams{...})
	factory.vlmClient = vlmMock.NewMockVLMClient()

	logger.Info("Client factory created",
		slog.String("provider", providerType))

	return factory, nil
}

// GetASRClient 获取 ASR 客户端（复用实例）
func (f *ClientFactory) GetASRClient() interfaces.ASRClient {
	return f.asrClient
}

// GetLLMClient 获取 LLM 客户端（复用实例）
func (f *ClientFactory) GetLLMClient() interfaces.LLMClient {
	return f.llmClient
}

// GetTTSClient 获取 TTS 客户端（复用实例）
func (f *ClientFactory) GetTTSClient() interfaces.TTSClient {
	return f.ttsClient
}

// GetVLMClient 获取 VLM 客户端（复用实例）
func (f *ClientFactory) GetVLMClient() interfaces.VLMClient {
	return f.vlmClient
}

// 注意：ASR 客户端是完全无状态的，不需要 InitForRequest
// 直接调用 SendAudio(ctx, reqID, audio) 即可

// ValidateClients 验证所有客户端是否已创建
func (f *ClientFactory) ValidateClients() error {
	if f.asrClient == nil {
		return fmt.Errorf("ASR client not initialized")
	}
	if f.llmClient == nil {
		return fmt.Errorf("LLM client not initialized")
	}
	if f.ttsClient == nil {
		return fmt.Errorf("TTS client not initialized")
	}
	// VLM 是可选的
	return nil
}
