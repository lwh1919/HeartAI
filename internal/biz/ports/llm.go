package ports

import (
	"demo/internal/infra/ai/interfaces"
)

// LLMClientFactory LLM 客户端工厂接口（端口层）
// 职责：创建 LLM 客户端，隔离应用层与基础设施层
// 注意：应用层依赖此接口，infra/ai.Factory 实现此接口
type LLMClientFactory interface {
	// CreateLLM 创建 LLM 客户端
	// config: LLM 配置（可选，nil 表示使用默认配置）
	CreateLLM(config map[string]any) (interfaces.LLMClient, error)
}
