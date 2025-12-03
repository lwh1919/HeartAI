package interfaces

import "context"

// Message LLM 消息结构
type Message struct {
	Role    string `json:"role"`    // "system", "user", "assistant"
	Content string `json:"content"` // 消息内容
}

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

// LLMClient 大语言模型客户端接口
type LLMClient interface {
	// Init 初始化客户端（每个连接调用一次）
	Init(params LLMClientParams)

	// AppendMessages 批量添加消息到历史
	AppendMessages(messages []Message)

	// SendMessage 发送消息并获取流式响应
	// responseChan 将接收流式响应，客户端负责关闭 channel
	SendMessage(message Message, responseChan chan LLMResponse)

	// ProviderName 返回 Provider 名称
	ProviderName() string

	// Messages 返回当前对话历史
	Messages() []Message

	// FilterMessages 过滤消息历史（用于控制上下文长度）
	FilterMessages(filterFunc func(message Message, index int) bool)
}

// BaseLLMClient 提供历史消息管理的基础实现
type BaseLLMClient struct {
	messages []Message
}

func (b *BaseLLMClient) AppendMessage(role, content string) {
	b.messages = append(b.messages, Message{
		Role:    role,
		Content: content,
	})
}

func (b *BaseLLMClient) AppendMessages(messages []Message) {
	b.messages = append(b.messages, messages...)
}

func (b *BaseLLMClient) GetMessages() []Message {
	return b.messages
}

func (b *BaseLLMClient) FilterMessages(filterFunc func(message Message, index int) bool) {
	filtered := make([]Message, 0, len(b.messages))
	for i, msg := range b.messages {
		if filterFunc(msg, i) {
			filtered = append(filtered, msg)
		}
	}
	b.messages = filtered
}
