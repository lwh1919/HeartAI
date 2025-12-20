package configkv

// ConfigKey 配置键类型
type ConfigKey string

// 配置键定义
// 参考 backend-ng/internal/configkv/keys.go
const (
	// 提示词配置
	GreetingPromptKey        ConfigKey = "prompt.greeting"          // 打招呼提示词
	DialogPromptKey          ConfigKey = "prompt.character.dialog"  // 角色对话系统提示词
	VLMPromptKey             ConfigKey = "prompt.vlm"               // VLM 分析提示词
	ASRPromptKey             ConfigKey = "prompt.asr"               // ASR 提示词
	MemorySummaryPromptKey   ConfigKey = "prompt.memory.summary"    // 记忆整合提示词
	MemoryLastRoundPromptKey ConfigKey = "prompt.memory.last_round" // 最近一轮摘要提示词

	// Provider 配置
	MemoryProviderKey ConfigKey = "provider.memory.summarize" // 记忆摘要使用的 Provider
	VLMProviderKey    ConfigKey = "provider.vlm"              // VLM 使用的 Provider
)

// AllKeys 返回所有已定义的配置键
func AllKeys() []ConfigKey {
	return []ConfigKey{
		GreetingPromptKey,
		DialogPromptKey,
		VLMPromptKey,
		ASRPromptKey,
		MemorySummaryPromptKey,
		MemoryLastRoundPromptKey,
		MemoryProviderKey,
		VLMProviderKey,
	}
}
