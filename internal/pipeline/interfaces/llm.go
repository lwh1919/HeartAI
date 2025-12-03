package interfaces

import (
	"context"
	"sync"
)

// LLMProvider 大语言模型接口
type LLMProvider interface {
	// Init 初始化对话历史
	Init(messages []Message) error

	// Chat 发送消息并获取流式响应
	// userInput: 用户输入文本
	// 返回: 流式文本 channel 和错误
	Chat(ctx context.Context, userInput string) (<-chan string, error)

	// AppendMessage 添加消息到对话历史
	AppendMessage(role, content string)

	// GetMessages 获取对话历史
	GetMessages() []Message
}

// Message 对话消息
type Message struct {
	Role    string // system, user, assistant
	Content string // 消息内容
}

// BaseLLMProvider 提供基础的消息管理实现
type BaseLLMProvider struct {
	messages []Message
	mu       sync.Mutex
}

// Init 初始化对话历史
func (b *BaseLLMProvider) Init(messages []Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.messages = make([]Message, len(messages))
	copy(b.messages, messages)
	return nil
}

// AppendMessage 添加消息到历史
func (b *BaseLLMProvider) AppendMessage(role, content string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.messages = append(b.messages, Message{
		Role:    role,
		Content: content,
	})
}

// GetMessages 获取对话历史
func (b *BaseLLMProvider) GetMessages() []Message {
	b.mu.Lock()
	defer b.mu.Unlock()

	result := make([]Message, len(b.messages))
	copy(result, b.messages)
	return result
}
