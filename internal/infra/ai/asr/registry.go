package asr

import (
	"demo/internal/infra/ai/interfaces"
	"demo/internal/infra/ai/registry"
)

// Registry ASR Provider 注册表
type Registry = registry.Registry[interfaces.ASRClient]

// NewRegistry 创建 ASR 注册表
func NewRegistry() *Registry {
	return registry.NewRegistry[interfaces.ASRClient]()
}
