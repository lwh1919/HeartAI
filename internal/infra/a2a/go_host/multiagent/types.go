// Package main 提供 Go MultiAgent Host 的核心数据结构
package multiagent

import (
	common "demo/internal/infra/a2a/go_common"

	"github.com/sashabaranov/go-openai"
)

// SessionState 会话状态
// 对应 Python ADK 的 state 机制
type SessionState struct {
	SessionID           string                         // 会话唯一标识
	SessionActive       bool                           // 会话是否活跃
	ActiveAgent         string                         // 当前活跃的 Agent 名称
	TaskID              string                         // 当前任务 ID
	ConversationHistory []openai.ChatCompletionMessage // 对话历史 (OpenAI 格式)
	Metadata            map[string]interface{}         // 元数据
}

// RegisteredAgent 已注册的 Remote Agent
// 对应 Python RemoteAgentConnections
type RegisteredAgent struct {
	Card   *common.AgentCard // Agent 卡片信息
	Client *common.A2AClient // A2A 客户端
}

// AgentInfo Agent 信息摘要
// 用于工具返回和列表展示
type AgentInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	URL         string `json:"url,omitempty"`
	Streaming   bool   `json:"streaming"`
}

// ToolExecutionResult 工具执行结果
type ToolExecutionResult struct {
	ToolName string // 工具名称
	Success  bool   // 执行是否成功
	Result   string // 结果内容 (JSON 字符串)
	Error    error  // 错误信息
}
