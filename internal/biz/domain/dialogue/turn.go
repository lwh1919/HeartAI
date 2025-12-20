package dialogue

import (
	"bytes"
	"time"

	"github.com/google/uuid"
	"github.com/openai/openai-go"
)

// Turn 对话轮次实体（充血模型）
// 职责：
// 1. 封装单次对话轮次的完整生命周期
// 2. 状态转换规则（Pending → Processing → Completed/Interrupted）
// 3. 业务规则：是否可以打断、是否完整
type Turn struct {
	// 不可变标识
	id         uuid.UUID
	dialogueID uuid.UUID

	// 对话内容
	userInput   string // 用户原始输入（文本或从 ASR 识别的文本）
	asrResult   string // ASR 识别结果
	llmResponse string // LLM 生成的回复
	ttsAudio    []byte // TTS 合成的音频
	audioURL    string // 用户音频 URL（可选）
	imageURL    string // 用户图片 URL（可选）
	vlmResult   string // VLM 分析结果（可选）

	// 状态
	state       TurnState
	startedAt   time.Time
	completedAt *time.Time
}

// NewTurn 创建新的 Turn 实体
func NewTurn(dialogueID uuid.UUID, audioURL, imageURL string) *Turn {
	return &Turn{
		id:         uuid.New(),
		dialogueID: dialogueID,
		audioURL:   audioURL,
		imageURL:   imageURL,
		state:      TurnStatePending,
		startedAt:  time.Now(),
	}
}

// LoadTurn 从持久化数据加载 Turn 实体（预留，目前 Turn 不持久化）
func LoadTurn(
	id, dialogueID uuid.UUID,
	userInput, asrResult, llmResponse string,
	ttsAudio []byte,
	audioURL, imageURL, vlmResult string,
	state TurnState,
	startedAt time.Time,
	completedAt *time.Time,
) *Turn {
	return &Turn{
		id:          id,
		dialogueID:  dialogueID,
		userInput:   userInput,
		asrResult:   asrResult,
		llmResponse: llmResponse,
		ttsAudio:    ttsAudio,
		audioURL:    audioURL,
		imageURL:    imageURL,
		vlmResult:   vlmResult,
		state:       state,
		startedAt:   startedAt,
		completedAt: completedAt,
	}
}

// ============ 业务行为（状态转换） ============

// StartProcessing 开始处理（Pending → Processing）
func (t *Turn) StartProcessing() error {
	if t.state != TurnStatePending {
		return ErrInvalidStateTransition
	}
	t.state = TurnStateProcessing
	return nil
}

// SetASRResult 设置 ASR 识别结果
func (t *Turn) SetASRResult(asrResult string) {
	t.asrResult = asrResult
	if t.userInput == "" {
		t.userInput = asrResult
	}
}

// SetLLMResponse 设置 LLM 生成的回复
func (t *Turn) SetLLMResponse(llmResponse string) {
	t.llmResponse = llmResponse
}

// SetTTSAudio 设置 TTS 合成的音频
func (t *Turn) SetTTSAudio(ttsAudio []byte) {
	t.ttsAudio = ttsAudio
}

// SetVLMResult 设置 VLM 分析结果
func (t *Turn) SetVLMResult(vlmResult string) {
	t.vlmResult = vlmResult
}

// Complete 完成轮次（Processing → Completed）
func (t *Turn) Complete() error {
	if t.state != TurnStateProcessing {
		return ErrInvalidStateTransition
	}

	// 业务规则：必须有 ASR、LLM、TTS 结果才算完成
	if !t.IsComplete() {
		return ErrTurnIncomplete
	}

	t.state = TurnStateCompleted
	now := time.Now()
	t.completedAt = &now
	return nil
}

// Interrupt 打断轮次（Processing → Interrupted）
func (t *Turn) Interrupt() error {
	if !t.CanBeInterrupted() {
		return ErrCannotInterrupt
	}

	t.state = TurnStateInterrupted
	now := time.Now()
	t.completedAt = &now
	return nil
}

// ============ 业务规则 ============

// CanBeInterrupted 判断是否可以打断
// 业务规则：只有 Processing 状态可以打断
func (t *Turn) CanBeInterrupted() bool {
	return t.state == TurnStateProcessing
}

// IsComplete 判断是否完整
// 业务规则：必须有 ASR、LLM、TTS 结果
func (t *Turn) IsComplete() bool {
	return t.asrResult != "" &&
		t.llmResponse != "" &&
		len(t.ttsAudio) > 0
}

// IsEnded 判断是否已结束（完成或打断）
func (t *Turn) IsEnded() bool {
	return t.state == TurnStateCompleted || t.state == TurnStateInterrupted
}

// ============ 对话消息转换 ============

// ToConversationMessages 将 Turn 转换为对话消息
// 用于构建对话历史传递给 LLM
func (t *Turn) ToConversationMessages() []openai.ChatCompletionMessageParamUnion {
	var messages []openai.ChatCompletionMessageParamUnion

	// 只有已完成的 Turn 才加入对话历史
	if t.state != TurnStateCompleted {
		return messages
	}

	// 用户消息
	if t.userInput != "" {
		messages = append(messages, openai.UserMessage(t.userInput))
	}

	// AI 回复
	if t.llmResponse != "" {
		messages = append(messages, openai.AssistantMessage(t.llmResponse))
	}

	return messages
}

// ============ Getters（只读访问） ============

func (t *Turn) ID() uuid.UUID           { return t.id }
func (t *Turn) DialogueID() uuid.UUID   { return t.dialogueID }
func (t *Turn) UserInput() string       { return t.userInput }
func (t *Turn) ASRResult() string       { return t.asrResult }
func (t *Turn) LLMResponse() string     { return t.llmResponse }
func (t *Turn) TTSAudio() []byte        { return t.ttsAudio }
func (t *Turn) TTSAudioCopy() []byte    { return bytes.Clone(t.ttsAudio) }
func (t *Turn) AudioURL() string        { return t.audioURL }
func (t *Turn) ImageURL() string        { return t.imageURL }
func (t *Turn) VLMResult() string       { return t.vlmResult }
func (t *Turn) State() TurnState        { return t.state }
func (t *Turn) StartedAt() time.Time    { return t.startedAt }
func (t *Turn) CompletedAt() *time.Time { return t.completedAt }

// Duration 计算轮次耗时
func (t *Turn) Duration() time.Duration {
	if t.completedAt == nil {
		return time.Since(t.startedAt)
	}
	return t.completedAt.Sub(t.startedAt)
}
