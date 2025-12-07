package interfaces

import (
	"context"

	"github.com/openai/openai-go"
)

// LLMClientParams LLM 客户端初始化参数
type LLMClientParams struct {
	Ctx          context.Context // 连接级上下文（用于中断）
	SystemPrompt string          // 系统提示词
	ReqID        string          // 请求 ID
}

// LLMResponseType LLM 响应类型
type LLMResponseType string

const (
	LLMResponseTypeDelta    LLMResponseType = "delta"    // 流式增量
	LLMResponseTypeComplete LLMResponseType = "complete" // 完整消息
)

// LLMResponse LLM 响应结构
type LLMResponse struct {
	Message string          // 响应内容
	Error   error           // 错误信息
	Type    LLMResponseType // 响应类型
}

// LLMClient 大语言模型客户端接口（使用 OpenAI SDK 类型）
type LLMClient interface {
	// Init 初始化客户端（每个连接调用一次）
	Init(params LLMClientParams)

	// AppendMessages 批量添加消息到历史
	AppendMessages(messages []openai.ChatCompletionMessageParamUnion)

	// SendMessage 发送消息并获取流式响应
	// responseChan 将接收流式响应，客户端负责关闭 channel
	SendMessage(message openai.ChatCompletionMessageParamUnion, responseChan chan LLMResponse)

	// ProviderName 返回 Provider 名称
	ProviderName() string

	// GetMessages 返回当前对话历史
	GetMessages() []openai.ChatCompletionMessageParamUnion

	// FilterMessages 过滤消息历史（用于控制上下文长度）
	FilterMessages(filterFunc func(message openai.ChatCompletionMessageParamUnion, index int) bool)
}
