package memory

import (
	"strings"

	"github.com/openai/openai-go"
)

// MessageFilter 消息过滤器（领域服务）
// 职责：封装"哪些消息应该被记忆"的业务规则
// 原则：业务规则在领域层，不依赖外部服务
type MessageFilter struct{}

// NewMessageFilter 创建消息过滤器
func NewMessageFilter() *MessageFilter {
	return &MessageFilter{}
}

// FilterForMemory 过滤用于记忆的消息（业务规则）
// 业务规则：
// 1. System 消息不应该被记忆（系统提示词不是对话内容）
// 2. Vision 分析结果不应该被记忆（以 [Vision] 开头的消息）
// 3. 保留用户和助手的正常对话
func (f *MessageFilter) FilterForMemory(
	messages []openai.ChatCompletionMessageParamUnion,
) []openai.ChatCompletionMessageParamUnion {
	var valid []openai.ChatCompletionMessageParamUnion

	for _, msg := range messages {
		if f.shouldRemember(msg) {
			valid = append(valid, msg)
		}
	}

	return valid
}

// shouldRemember 判断消息是否应该被记忆（业务规则）
func (f *MessageFilter) shouldRemember(
	msg openai.ChatCompletionMessageParamUnion,
) bool {
	// 业务规则 1: System 消息不记忆
	// 原因：System 消息是系统提示词，不是对话内容
	if msg.OfSystem != nil {
		return false
	}

	// 业务规则 2: Vision 分析结果不记忆
	// 原因：[Vision] 开头的消息是视觉分析的技术输出，不是对话内容
	if msg.OfAssistant != nil {
		content := msg.OfAssistant.Content
		if content.OfString.Valid() {
			if strings.HasPrefix(content.OfString.Value, "[Vision]") {
				return false
			}
		}
	}

	// 其他消息应该被记忆（用户消息、助手的正常回复）
	return true
}
