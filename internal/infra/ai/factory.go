// internal/infra/ai/factory.go
package ai

import (
	"fmt"
	"log/slog"

	"demo/internal/infra/ai/asr"
	"demo/internal/infra/ai/interfaces"
	"demo/internal/infra/ai/llm"
	"demo/internal/infra/ai/tts"
	"demo/internal/infra/ai/vlm"
)

// Factory AI 客户端工厂
type Factory struct {
	logger      *slog.Logger
	asrRegistry *asr.Registry
	// TODO: 未来添加其他注册表
	llmRegistry *llm.Registry
	ttsRegistry *tts.Registry
	vlmRegistry *vlm.Registry
}

// FactoryParams 工厂参数
type FactoryParams struct {
	Logger      *slog.Logger
	ASRRegistry *asr.Registry
	LLMRegistry *llm.Registry
	VLMRegistry *vlm.Registry
	TTSRegistry *tts.Registry
}

// NewFactory 创建工厂
func NewFactory(params FactoryParams) *Factory {
	return &Factory{
		logger:      params.Logger,
		asrRegistry: params.ASRRegistry,
		llmRegistry: params.LLMRegistry,
		vlmRegistry: params.VLMRegistry,
		ttsRegistry: params.TTSRegistry,
	}
}

// CreateASR 创建 ASR 客户端
func (f *Factory) CreateASR(earConfig map[string]any) (interfaces.ASRClient, error) {
	client, err := asr.Create(f.asrRegistry, f.logger)
	if err != nil {
		return nil, fmt.Errorf("create ASR client: %w", err)
	}
	return client, nil
}

// CreateLLM 创建 LLM 客户端
func (f *Factory) CreateLLM(brainConfig map[string]any) (interfaces.LLMClient, error) {
	llmClient, err := llm.Create(f.llmRegistry, f.logger)
	if err != nil {
		return nil, fmt.Errorf("create LLM client: %w", err)
	}
	return llmClient, nil
}

// CreateTTS 创建 TTS 客户端
func (f *Factory) CreateTTS(voiceConfig map[string]any) (interfaces.TTSClient, error) {
	ttsClient, err := tts.Create(f.ttsRegistry, f.logger)
	if err != nil {
		return nil, fmt.Errorf("create TTS client: %w", err)
	}
	return ttsClient, nil
}

// CreateVLM 创建 VLM 客户端
func (f *Factory) CreateVLM(eyeConfig map[string]any) (interfaces.VLMClient, error) {
	if eyeConfig == nil {
		return nil, nil
	}

	vlmClient, err := vlm.Create(f.vlmRegistry, f.logger)
	if err != nil {
		f.logger.Warn("Failed to create VLM client", slog.String("error", err.Error()))
		return nil, nil
	}

	return vlmClient, nil
}
