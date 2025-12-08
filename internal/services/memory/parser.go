package memory

import (
	"fmt"
	"strings"

	"github.com/openai/openai-go"
)

// 占位符常量
// 参考 backend-ng/internal/grpc/services/realtime/memory/constants.go
const (
	PlaceholderCharacterLanguage = "character_language"
	PlaceholderMemory            = "memory"
	PlaceholderMessages          = "messages"
	PlaceholderLastSummary       = "last_summary"
	PlaceholderLastRoundSummary  = "last_round_summary"
	PlaceholderClientTimezone    = "client_timezone"
)

// 默认回退值
const (
	NoneValue       = "None"
	NoProvidedValue = "No provided"
	DefaultLanguage = "en-US"
)

// replaceAllPlaceholder 替换所有占位符
// 支持两种格式：${key} 和 $key$
// 参考 backend-ng/internal/grpc/services/realtime/memory/parser.go
func replaceAllPlaceholder(prompt string, placeholder string, value string, fallback string) string {
	supportedTags := []string{"${%s}", "$%s$"}

	// 使用 value，如果为空则使用 fallback
	actualValue := value
	if actualValue == "" {
		actualValue = fallback
	}

	for _, tag := range supportedTags {
		formattedTag := fmt.Sprintf(tag, placeholder)
		prompt = strings.ReplaceAll(prompt, formattedTag, actualValue)
	}

	return prompt
}

// ParseCommonPlaceholders 解析通用占位符（如 character_language）
// 参考 backend-ng/internal/grpc/services/realtime/memory/parser.go:ParseCommonPlaceholders
func ParseCommonPlaceholders(prompt string, characterLanguage string) string {
	return replaceAllPlaceholder(prompt, PlaceholderCharacterLanguage, characterLanguage, DefaultLanguage)
}

// SummarizeParams 摘要参数
type SummarizeParams struct {
	CharacterLanguage string
	Prompt            string
	Messages          []openai.ChatCompletionMessageParamUnion
	LastSummary       string
}

// ParseSummarizeMessagesPrompt 解析长期记忆摘要提示词
// 参考 backend-ng/internal/grpc/services/realtime/memory/parser.go:ParseSummarizeMessagesPrompt
func ParseSummarizeMessagesPrompt(params SummarizeParams, fallbackPrompt string) string {
	prompt := params.Prompt
	if prompt == "" {
		prompt = fallbackPrompt
	}

	// 1. 替换通用占位符
	prompt = ParseCommonPlaceholders(prompt, params.CharacterLanguage)

	// 2. 替换 $memory$ 或 $last_summary$
	prompt = replaceAllPlaceholder(prompt, PlaceholderMemory, params.LastSummary, NoneValue)
	prompt = replaceAllPlaceholder(prompt, PlaceholderLastSummary, params.LastSummary, NoneValue)

	// 3. 转换 Messages 为文本并替换 $messages$
	messagesText := formatMessagesAsText(params.Messages)
	prompt = replaceAllPlaceholder(prompt, PlaceholderMessages, messagesText, NoProvidedValue)

	return prompt
}

// LastRoundParams 最近一轮对话摘要参数
type LastRoundParams struct {
	CharacterLanguage string
	Prompt            string
	Messages          []openai.ChatCompletionMessageParamUnion
}

// ParseLastRoundPrompt 解析最近一轮对话摘要提示词
func ParseLastRoundPrompt(params LastRoundParams, fallbackPrompt string) string {
	prompt := params.Prompt
	if prompt == "" {
		prompt = fallbackPrompt
	}

	// 1. 替换通用占位符
	prompt = ParseCommonPlaceholders(prompt, params.CharacterLanguage)

	// 2. 转换 Messages 为文本并替换 $messages$
	messagesText := formatMessagesAsText(params.Messages)
	prompt = replaceAllPlaceholder(prompt, PlaceholderMessages, messagesText, NoProvidedValue)

	return prompt
}

// GreetingParams 打招呼提示词参数
type GreetingParams struct {
	CharacterLanguage string
	ClientTimezone    string
	LastRoundSummary  string
}

// ParseGreetingPrompt 解析打招呼提示词
func ParseGreetingPrompt(basePrompt string, params GreetingParams) string {
	prompt := basePrompt

	// 1. 替换通用占位符
	prompt = ParseCommonPlaceholders(prompt, params.CharacterLanguage)

	// 2. 替换客户端时区
	prompt = replaceAllPlaceholder(prompt, PlaceholderClientTimezone, params.ClientTimezone, "")

	// 3. 替换最近一轮摘要
	prompt = replaceAllPlaceholder(prompt, PlaceholderLastRoundSummary, params.LastRoundSummary, "N/A")

	return prompt
}

// formatMessagesAsText 将对话消息转换为文本格式
// 参考 backend-ng/internal/grpc/services/realtime/memory/common.go:extractMessageText
func formatMessagesAsText(messages []openai.ChatCompletionMessageParamUnion) string {
	var builder strings.Builder

	for i, msg := range messages {
		// 使用 openai-go 的联合类型访问方式
		if msg.OfUser != nil {
			content := msg.OfUser.Content
			if content.OfString.Valid() {
				builder.WriteString(fmt.Sprintf("user: %s", content.OfString.Value))
			}
		} else if msg.OfAssistant != nil {
			content := msg.OfAssistant.Content
			if content.OfString.Valid() {
				builder.WriteString(fmt.Sprintf("assistant: %s", content.OfString.Value))
			}
		} else if msg.OfSystem != nil {
			content := msg.OfSystem.Content
			if content.OfString.Valid() {
				builder.WriteString(fmt.Sprintf("system: %s", content.OfString.Value))
			}
		}

		if i < len(messages)-1 {
			builder.WriteString("\n")
		}
	}

	return strings.TrimSpace(builder.String())
}
