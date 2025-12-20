package conversation

// AIConfigParams AI 配置参数（值对象）
// 用于传递配置，避免基础设施层依赖领域对象
type AIConfigParams struct {
	EarConfig   map[string]any // ASR 配置
	BrainConfig map[string]any // LLM 配置
	VoiceConfig map[string]any // TTS 配置
	EyeConfig   map[string]any // VLM 配置
}
