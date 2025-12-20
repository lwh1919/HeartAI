package character

// AIConfig AI 配置值对象（不可变）
// 值对象特征：没有唯一标识，通过属性值判断相等性，不可变
type AIConfig struct {
	Brain map[string]any // LLM 配置
	Voice map[string]any // TTS 配置
	Ear   map[string]any // ASR 配置
	Eye   map[string]any // VLM 配置
}

// NewAIConfig 创建 AI 配置值对象
func NewAIConfig(brain, voice, ear, eye map[string]any) *AIConfig {
	return &AIConfig{
		Brain: brain,
		Voice: voice,
		Ear:   ear,
		Eye:   eye,
	}
}
