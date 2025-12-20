package tts

import (
	"demo/internal/infra/ai/interfaces"
	"demo/internal/infra/ai/registry"
)

// Registry TTS Provider 注册表（注册 BaseTTSClient）
type Registry = registry.Registry[interfaces.BaseTTSClient]

// NewRegistry 创建 TTS 注册表
func NewRegistry() *Registry {
	return registry.NewRegistry[interfaces.BaseTTSClient]()
}
