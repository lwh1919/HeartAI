package llm

import (
	"demo/internal/infra/ai/interfaces"
	"demo/internal/infra/ai/registry"
)

// Registry LLM Provider 注册表
type Registry = registry.Registry[interfaces.LLMClient]

// NewRegistry 创建 LLM 注册表
func NewRegistry() *Registry {
	return registry.NewRegistry[interfaces.LLMClient]()
}
