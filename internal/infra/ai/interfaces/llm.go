package interfaces

import (
	"context"

	"github.com/openai/openai-go"
)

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

// LLMClient 大语言模型客户端接口（完全无状态）
// 每次调用传入完整对话历史，不保存任何业务状态
type LLMClient interface {
	// CreateChatCompletion 创建对话（无状态调用）
	// 每次调用传入完整对话历史
	// ctx: 请求上下文
	// messages: 完整对话历史（包含 system prompt）
	// responseChan: 响应通道（客户端负责关闭）
	CreateChatCompletion(
		ctx context.Context,
		messages []openai.ChatCompletionMessageParamUnion,
		responseChan chan LLMResponse,
	)

	// ProviderName 返回 Provider 名称
	ProviderName() string
}
