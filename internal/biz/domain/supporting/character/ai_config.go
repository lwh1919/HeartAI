package character

// AIConfig AI 配置值对象（不可变）
// 值对象特征：没有唯一标识，通过属性值判断相等性，不可变
type AIConfig struct {
	brain map[string]any // LLM 配置
	voice map[string]any // TTS 配置
	ear   map[string]any // ASR 配置
	eye   map[string]any // VLM 配置
}

// NewAIConfig 创建 AI 配置值对象
func NewAIConfig(brain, voice, ear, eye map[string]any) *AIConfig {
	return &AIConfig{
		brain: brain,
		voice: voice,
		ear:   ear,
		eye:   eye,
	}
}

// Getters（返回原始 map，实用主义设计）
func (c *AIConfig) Brain() map[string]any { return c.brain }
func (c *AIConfig) Voice() map[string]any { return c.voice }
func (c *AIConfig) Ear() map[string]any   { return c.ear }
func (c *AIConfig) Eye() map[string]any   { return c.eye }
