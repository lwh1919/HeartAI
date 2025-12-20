package dialogue

import (
	"fmt"
	"time"

	"demo/internal/biz/domain/character"

	"github.com/google/uuid"
	"github.com/openai/openai-go"
)

// RealtimeDialogue 实时对话聚合根（充血模型）
// 职责：
// 1. 管理对话的完整生命周期
// 2. 管理 Turn 集合（对话历史）
// 3. 业务规则：打断逻辑、状态转换
//
// 注意：此对象不是并发安全的，必须由调用者保证串行访问
// （在当前架构中，所有访问都在 WebSocket 消息循环的主 goroutine 中）
type RealtimeDialogue struct {
	// 不可变标识
	id          uuid.UUID
	userID      uuid.UUID
	characterID uuid.UUID

	// 关联角色（值对象）
	character *character.Character

	// 对话配置
	systemPrompt string

	// Turn 集合（对话历史）
	turns       []*Turn
	currentTurn *Turn

	// 状态
	status    DialogueStatus
	startedAt time.Time
	endedAt   *time.Time

	// 会话级状态（从协议层移到领域层）
	sessionStarted bool   // 会话是否已开始
	currentReqID   string // 当前请求 ID
	lastImageURL   string // 最后一次的图像 URL（跨 Turn）
}

// NewRealtimeDialogue 创建新的实时对话聚合根
func NewRealtimeDialogue(
	userID, characterID uuid.UUID,
	char *character.Character,
) *RealtimeDialogue {
	return &RealtimeDialogue{
		id:          uuid.New(),
		userID:      userID,
		characterID: characterID,
		character:   char,
		turns:       make([]*Turn, 0),
		status:      DialogueStatusActive,
		startedAt:   time.Now(),
	}
}

// ============ 业务行为（Turn 管理） ============

// StartNewTurn 开始新的对话轮次
// 业务规则：如果当前有 Turn 正在进行，自动打断它（实现打断功能）
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) StartNewTurn(audioURL, imageURL string) (*Turn, error) {
	// 业务规则：对话必须处于 Active 状态
	if d.status != DialogueStatusActive {
		return nil, ErrDialogueEnded
	}

	// 业务规则：如果当前有 Turn 正在进行，自动打断它
	// 这实现了用户打断 AI 说话的功能
	if d.currentTurn != nil && !d.currentTurn.IsEnded() {
		// 打断当前 Turn
		if err := d.currentTurn.Interrupt(); err != nil {
			return nil, fmt.Errorf("interrupt current turn: %w", err)
		}
	}

	// 创建新 Turn
	turn := NewTurn(d.id, audioURL, imageURL)
	if err := turn.StartProcessing(); err != nil {
		return nil, err
	}

	d.turns = append(d.turns, turn)
	d.currentTurn = turn

	return turn, nil
}

// InterruptCurrentTurn 打断当前轮次
// 业务规则：只有进行中的 Turn 才能打断
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) InterruptCurrentTurn() error {
	if d.currentTurn == nil {
		return ErrNoActiveTurn
	}

	// 调用 Turn 的业务方法
	return d.currentTurn.Interrupt()
}

// CompleteCurrentTurn 完成当前轮次
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) CompleteCurrentTurn() error {
	if d.currentTurn == nil {
		return ErrNoActiveTurn
	}

	// 调用 Turn 的业务方法
	return d.currentTurn.Complete()
}

// CanStartNewTurn 判断是否可以开始新的 Turn
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) CanStartNewTurn() bool {
	if d.status != DialogueStatusActive {
		return false
	}

	return d.currentTurn == nil || d.currentTurn.IsEnded()
}

// ============ 业务行为（会话状态管理） ============

// StartSession 开始会话
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) StartSession() error {
	if d.sessionStarted {
		return ErrDialogueSessionAlreadyStarted
	}

	d.sessionStarted = true
	return nil
}

// IsSessionStarted 判断会话是否已开始
func (d *RealtimeDialogue) IsSessionStarted() bool {
	return d.sessionStarted
}

// SetCurrentReqID 设置当前请求 ID
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) SetCurrentReqID(reqID string) {
	d.currentReqID = reqID
}

// GetCurrentReqID 获取当前请求 ID
func (d *RealtimeDialogue) GetCurrentReqID() string {
	return d.currentReqID
}

// SetLastImageURL 设置最后一次的图像 URL
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) SetLastImageURL(url string) {
	d.lastImageURL = url
}

// GetLastImageURL 获取最后一次的图像 URL
func (d *RealtimeDialogue) GetLastImageURL() string {
	return d.lastImageURL
}

// ============ 业务行为（对话生命周期） ============

// SetSystemPrompt 设置系统提示词
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) SetSystemPrompt(systemPrompt string) {
	d.systemPrompt = systemPrompt
}

// End 结束对话
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) End() error {
	if d.status == DialogueStatusEnded {
		return ErrDialogueEnded
	}

	d.status = DialogueStatusEnded
	now := time.Now()
	d.endedAt = &now

	return nil
}

// MarkError 标记对话为异常状态
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) MarkError() {
	d.status = DialogueStatusError
	now := time.Now()
	d.endedAt = &now
}

// ============ 业务查询（对话历史） ============

// GetRecentHistory 获取最近 N 轮对话
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) GetRecentHistory(limit int) []*Turn {
	if limit <= 0 {
		return nil
	}

	total := len(d.turns)
	if total == 0 {
		return nil
	}

	start := total - limit
	if start < 0 {
		start = 0
	}

	// 返回副本，避免外部修改
	history := make([]*Turn, total-start)
	copy(history, d.turns[start:])
	return history
}

// GetConversationMessages 获取所有对话消息（用于 LLM 上下文）
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) GetConversationMessages() []openai.ChatCompletionMessageParamUnion {
	var messages []openai.ChatCompletionMessageParamUnion

	// 系统提示词
	if d.systemPrompt != "" {
		messages = append(messages, openai.SystemMessage(d.systemPrompt))
	}

	// 所有已完成的 Turn
	for _, turn := range d.turns {
		if turn.State() == TurnStateCompleted {
			messages = append(messages, turn.ToConversationMessages()...)
		}
	}

	return messages
}

// GetTurnCount 获取 Turn 总数
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) GetTurnCount() int {
	return len(d.turns)
}

// GetCompletedTurnCount 获取已完成的 Turn 数量
// 注意：调用者必须保证串行访问
func (d *RealtimeDialogue) GetCompletedTurnCount() int {
	count := 0
	for _, turn := range d.turns {
		if turn.State() == TurnStateCompleted {
			count++
		}
	}
	return count
}

// ============ Getters（只读访问） ============

func (d *RealtimeDialogue) ID() uuid.UUID                   { return d.id }
func (d *RealtimeDialogue) UserID() uuid.UUID               { return d.userID }
func (d *RealtimeDialogue) CharacterID() uuid.UUID          { return d.characterID }
func (d *RealtimeDialogue) Character() *character.Character { return d.character }
func (d *RealtimeDialogue) SystemPrompt() string            { return d.systemPrompt }
func (d *RealtimeDialogue) CurrentTurn() *Turn {
	return d.currentTurn
}
func (d *RealtimeDialogue) Status() DialogueStatus { return d.status }
func (d *RealtimeDialogue) StartedAt() time.Time   { return d.startedAt }
func (d *RealtimeDialogue) EndedAt() *time.Time    { return d.endedAt }

// Duration 计算对话耗时
func (d *RealtimeDialogue) Duration() time.Duration {
	if d.endedAt == nil {
		return time.Since(d.startedAt)
	}
	return d.endedAt.Sub(d.startedAt)
}

// IsActive 判断对话是否活跃
func (d *RealtimeDialogue) IsActive() bool {
	return d.status == DialogueStatusActive
}

// IsEnded 判断对话是否已结束
func (d *RealtimeDialogue) IsEnded() bool {
	return d.status == DialogueStatusEnded || d.status == DialogueStatusError
}
