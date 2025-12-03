package pipeline

import (
	"fmt"
	"log/slog"
	"os"

	"demo/internal/pipeline/asr"
	"demo/internal/pipeline/interfaces"
	"demo/internal/pipeline/llm"
	"demo/internal/pipeline/tts"
	"demo/internal/pipeline/vlm"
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

	// 创建 ASR 客户端（根据 ASR_PROVIDER 环境变量）
	asrClient, err := asr.NewASRClient(logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create ASR client: %w", err)
	}
	factory.asrClient = asrClient

	// 创建 LLM 客户端（根据 LLM_PROVIDER 环境变量）
	llmClient, err := llm.NewLLMClient(logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create LLM client: %w", err)
	}
	factory.llmClient = llmClient

	// 创建 TTS 客户端（根据 TTS_PROVIDER 环境变量）
	ttsProvider := os.Getenv("TTS_PROVIDER")
	ttsClient, err := tts.NewTTSClientFromProvider(tts.NewTTSClientFromProviderParams{
		ProviderType: ttsProvider,
		Logger:       logger,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create TTS client: %w", err)
	}
	factory.ttsClient = ttsClient

	// 创建 VLM 客户端（根据 VLM_PROVIDER 环境变量）
	vlmClient, err := vlm.NewVLMClient(logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create VLM client: %w", err)
	}
	factory.vlmClient = vlmClient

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
