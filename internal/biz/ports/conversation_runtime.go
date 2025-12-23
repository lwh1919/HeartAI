package ports

import (
	"context"

	"github.com/openai/openai-go"
)

// ConversationRuntime 对话运行时接口（技术能力接口）
// 业务层（Session）依赖此接口，不依赖具体实现
//
// DDD定位：基础层接口（依赖倒置）
// 职责：封装技术实现细节（ASR→LLM→TTS Pipeline）
type ConversationRuntime interface {
	// ProcessSpeech 处理语音输入（技术执行：ASR→LLM→TTS）
	// 参数由业务层提供，返回事件流
	ProcessSpeech(ctx context.Context, req ProcessSpeechRequest) (<-chan RuntimeEvent, error)

	// Close 关闭运行时，释放技术资源
	Close() error
}

// ProcessSpeechRequest 处理请求（DTO，业务→技术）
type ProcessSpeechRequest struct {
	AudioURL  string
	ImageURL  string
	Messages  []openai.ChatCompletionMessageParamUnion
	VLMPrompt string
}

// RuntimeEvent 运行时事件（DTO，技术→业务）
type RuntimeEvent struct {
	Type RuntimeEventType

	// 事件数据
	ASRResult   string
	LLMChunk    string
	LLMComplete string
	TTSChunk    []byte
	TTSComplete []byte
	VLMResult   string

	IsLast bool
	Error  error
}

// RuntimeEventType 事件类型
type RuntimeEventType string

const (
	RuntimeEventASR   RuntimeEventType = "asr"
	RuntimeEventLLM   RuntimeEventType = "llm"
	RuntimeEventTTS   RuntimeEventType = "tts"
	RuntimeEventVLM   RuntimeEventType = "vlm"
	RuntimeEventError RuntimeEventType = "error"
)
