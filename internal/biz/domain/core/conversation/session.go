package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"

	"demo/internal/biz/ports"

	"sync/atomic"

	"github.com/google/uuid"
	"github.com/openai/openai-go"
)

// ConversationSession 对话会话聚合根（核心域）
// 关键设计：持有Runtime接口，管理自己的生命周期
//
// 职责：
// 1. 管理对话历史（messages）
// 2. 历史裁剪规则（避免context过长）
// 3. 会话状态管理
// 4. 业务规则：上下文准备、可打断判断
//
// 不包含：任何技术实现（ASR/LLM/TTS）
type ConversationSession struct {
	// 不可变标识
	id          uuid.UUID
	userID      uuid.UUID
	characterID uuid.UUID

	// 业务状态（对话历史）
	messages []openai.ChatCompletionMessageParamUnion

	// 技术能力（依赖接口，不依赖具体实现）⭐
	runtime ports.ConversationRuntime

	// 生命周期状态
	active atomic.Bool

	// 当前处理的context（用于打断）⭐
	currentProcessCtx    context.Context
	currentProcessCancel context.CancelFunc
	processMu            sync.Mutex
}

// NewConversationSession 工厂方法
// 关键：注入Runtime接口
func NewConversationSession(
	userID uuid.UUID,
	characterID uuid.UUID,
	systemPrompt string,
	runtime ports.ConversationRuntime, // ⭐ 注入技术能力
) *ConversationSession {
	active := atomic.Bool{}
	active.Store(true)
	return &ConversationSession{
		id:          uuid.New(),
		userID:      userID,
		characterID: characterID,
		messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(systemPrompt),
		},
		runtime: runtime,
		active:  active,
	}
}

// ProcessSpeech 处理语音输入（业务方法）
// 关键：业务规则在这里，技术执行委托给Runtime
// 打断机制：每次新调用自动取消旧的处理（模仿backend-ng的pipelineCleanup）⭐
func (s *ConversationSession) ProcessSpeech(
	ctx context.Context,
	audioURL, imageURL, vlmPrompt string,
) (<-chan ports.RuntimeEvent, error) {
	// 业务规则1：检查会话状态
	if s.active.Load() == false {
		return nil, ErrSessionNotActive
	}

	// 业务规则2：裁剪历史（避免context过长）
	if len(s.messages) > 100 {
		s.trimHistory()
	}

	// 打断逻辑：如果有正在进行的处理，先取消（模仿backend pipelineCleanup）⭐
	s.processMu.Lock()
	if s.currentProcessCancel != nil {
		s.currentProcessCancel() // 取消旧的context
		// 注意：不需要等待，goroutine会通过ctx.Done()感知并自动停止
	}

	// 创建新的可取消context（模仿backend pipelineInit）⭐
	processCtx, cancel := context.WithCancel(ctx)
	s.currentProcessCtx = processCtx
	s.currentProcessCancel = cancel
	s.processMu.Unlock()

	// 业务规则3：准备上下文数据
	messages := s.getMessagesForLLM()

	jsonBytes, _ := json.MarshalIndent(messages, "", "  ")
	slog.Info("聊天记录", slog.String("messages", string(jsonBytes)))
	// 技术执行：调用Runtime（传递可取消的context）⭐
	req := ports.ProcessSpeechRequest{
		AudioURL:  audioURL,
		ImageURL:  imageURL,
		Messages:  messages,
		VLMPrompt: vlmPrompt,
	}

	return s.runtime.ProcessSpeech(processCtx, req) // 使用可取消的context
}

// ProcessText 处理文本输入（业务方法）
//
// 与 ProcessSpeech 的区别：跳过 ASR，直接进入 LLM
func (s *ConversationSession) ProcessText(
	ctx context.Context,
	userText, imageURL, vlmPrompt string,
) (<-chan ports.RuntimeEvent, error) {
	// 业务规则1：检查会话状态
	if s.active.Load() == false {
		return nil, ErrSessionNotActive
	}

	// 业务规则2：验证输入
	if userText == "" {
		return nil, errors.New("user text is required")
	}

	// 业务规则3：裁剪历史（避免context过长）
	if len(s.messages) > 100 {
		s.trimHistory()
	}

	// 打断逻辑：如果有正在进行的处理，先取消
	s.processMu.Lock()
	if s.currentProcessCancel != nil {
		s.currentProcessCancel()
	}

	// 创建新的可取消context
	processCtx, cancel := context.WithCancel(ctx)
	s.currentProcessCtx = processCtx
	s.currentProcessCancel = cancel
	s.processMu.Unlock()

	// 业务规则4：准备上下文数据（包含用户文本）
	messages := s.getMessagesForLLM()
	messages = append(messages, openai.UserMessage(userText))

	jsonBytes, _ := json.MarshalIndent(messages, "", "  ")
	slog.Info("聊天记录", slog.String("messages", string(jsonBytes)))

	// 技术执行：调用Runtime
	// 关键：AudioURL 为空，触发 processTextInput
	req := ports.ProcessSpeechRequest{
		AudioURL:  "", // ⭐ 空字符串触发文本模式
		ImageURL:  imageURL,
		Messages:  messages,
		VLMPrompt: vlmPrompt,
	}

	return s.runtime.ProcessSpeech(processCtx, req)
}

// UpdateTurn 更新对话轮次（业务规则）
func (s *ConversationSession) UpdateTurn(userInput, aiResponse string) error {
	if s.active.Load() == false {
		return ErrSessionNotActive
	}
	slog.Info("添加事件", slog.String("userInput", userInput), slog.String("aiResponse", aiResponse))
	// 业务规则：添加对话历史
	s.messages = append(s.messages,
		openai.UserMessage(userInput),
		openai.AssistantMessage(aiResponse),
	)
	return nil
}

func (s *ConversationSession) UpdateTurnByVlm(VlmaiResponse string) error {
	if s.active.Load() == false {
		return ErrSessionNotActive
	}
	slog.Info("VLM 记录", slog.String("vlmaiResponse", VlmaiResponse))
	// 业务规则：添加对话历史
	s.messages = append(s.messages,
		openai.AssistantMessage(VlmaiResponse),
	)
	return nil
}

// CancelCurrentProcess 取消当前正在进行的处理（用于打断）
//
// 业务场景：用户开始说话时，需要立即打断 AI 的回复
// 参考 backend-ng 的 interrupt 机制
func (s *ConversationSession) CancelCurrentProcess() {
	s.processMu.Lock()
	defer s.processMu.Unlock()

	if s.currentProcessCancel != nil {
		s.currentProcessCancel() // 取消当前处理
		// 注意：不清空 cancel 函数，下次调用 ProcessSpeech 会重新创建
	}
}

// Close 结束会话（管理自己的生命周期）⭐
func (s *ConversationSession) Close() error {
	if s.active.Load() == false {
		return ErrSessionNotActive
	}

	// 1. 取消当前正在进行的处理（如果有）⭐
	s.processMu.Lock()
	if s.currentProcessCancel != nil {
		s.currentProcessCancel()
		s.currentProcessCancel = nil
		s.currentProcessCtx = nil
	}
	s.processMu.Unlock()

	// 2. 更新业务状态
	s.active.Store(false)

	// 3. 释放技术资源（调用Runtime）
	return s.runtime.Close()
}

// trimHistory 裁剪历史（业务规则：保留系统提示词+最近20轮）
func (s *ConversationSession) trimHistory() {
	const keepTurns = 20
	if len(s.messages) <= keepTurns*2+1 {
		return
	}
	systemMsg := s.messages[0]
	recentMsgs := s.messages[len(s.messages)-keepTurns*2:]
	s.messages = append([]openai.ChatCompletionMessageParamUnion{systemMsg}, recentMsgs...)
}

// getMessagesForLLM 获取用于LLM的消息（业务规则：可能过滤、重组）
func (s *ConversationSession) getMessagesForLLM() []openai.ChatCompletionMessageParamUnion {
	// 返回副本，防止外部修改
	result := make([]openai.ChatCompletionMessageParamUnion, len(s.messages))
	copy(result, s.messages)
	return result
}

// Getters
func (s *ConversationSession) ID() uuid.UUID          { return s.id }
func (s *ConversationSession) UserID() uuid.UUID      { return s.userID }
func (s *ConversationSession) CharacterID() uuid.UUID { return s.characterID }
func (s *ConversationSession) IsActive() bool         { return s.active.Load() == true }

// Messages 返回对话历史（副本，防止外部修改）
func (s *ConversationSession) Messages() []openai.ChatCompletionMessageParamUnion {
	result := make([]openai.ChatCompletionMessageParamUnion, len(s.messages))
	copy(result, s.messages)
	return result
}

// TurnCount 对话轮数统计
func (s *ConversationSession) TurnCount() int {
	if len(s.messages) <= 1 {
		return 0
	}
	return (len(s.messages) - 1) / 2
}
