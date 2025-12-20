package vlm

import (
	"demo/internal/infra/ai/interfaces"
	"demo/internal/infra/ai/registry"
)

// Registry VLM Provider 注册表
type Registry = registry.Registry[interfaces.VLMClient]

// NewRegistry 创建 VLM 注册表
func NewRegistry() *Registry {
	return registry.NewRegistry[interfaces.VLMClient]()
}
