package memory

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/openai/openai-go"
)

// Memory 记忆聚合根（充血领域模型）
// 职责：封装记忆相关的业务规则和行为
// 原则：只操作内存状态，不调用 Repository
type Memory struct {
	// 不可变标识
	id          uuid.UUID
	userID      uuid.UUID
	characterID uuid.UUID

	// 可变状态（封装，只能通过方法修改）
	longTermMemory  string // 长期记忆摘要
	lastRoundMemory string // 最近一轮对话摘要
	updatedAt       time.Time
}

// Summarizer 摘要生成领域服务接口（依赖注入）
// 注意：这是领域服务，不是 Repository
type Summarizer interface {
	SummarizeLastRound(ctx context.Context, messages []openai.ChatCompletionMessageParamUnion) (string, error)
	ConsolidateMemory(ctx context.Context, existingMemory string, messages []openai.ChatCompletionMessageParamUnion) (string, error)
}

// NewMemory 工厂方法（从数据库加载）
func NewMemory(
	id, userID, characterID uuid.UUID,
	longTerm, lastRound string,
	updatedAt time.Time,
) *Memory {
	return &Memory{
		id:              id,
		userID:          userID,
		characterID:     characterID,
		longTermMemory:  longTerm,
		lastRoundMemory: lastRound,
		updatedAt:       updatedAt,
	}
}

// NewEmptyMemory 创建空记忆（新用户，首次对话）
func NewEmptyMemory(userID, characterID uuid.UUID) *Memory {
	return &Memory{
		id:              uuid.New(),
		userID:          userID,
		characterID:     characterID,
		longTermMemory:  "",
		lastRoundMemory: "",
		updatedAt:       time.Now(),
	}
}

// ========== Getters（只读访问，符合封装原则）==========

func (m *Memory) ID() uuid.UUID           { return m.id }
func (m *Memory) UserID() uuid.UUID       { return m.userID }
func (m *Memory) CharacterID() uuid.UUID  { return m.characterID }
func (m *Memory) LongTermMemory() string  { return m.longTermMemory }
func (m *Memory) LastRoundMemory() string { return m.lastRoundMemory }
func (m *Memory) UpdatedAt() time.Time    { return m.updatedAt }

// ========== 业务行为（充血模型核心）==========

// ConsolidateFromConversation 从对话中整合记忆（核心业务逻辑）
// 注意：只修改内存中的状态，不调用数据库
// 持久化由应用服务（Usecase）负责
func (m *Memory) ConsolidateFromConversation(
	ctx context.Context,
	messages []openai.ChatCompletionMessageParamUnion,
	summarizer Summarizer, // 领域服务，不是 Repository
) error {
	// 业务规则 1: 过滤无效消息
	validMessages := m.filterValidMessages(messages)
	if len(validMessages) == 0 {
		return nil // 没有有效消息，不需要整合
	}

	// 业务规则 2: 生成最近一轮摘要（调用领域服务）
	lastRound, err := summarizer.SummarizeLastRound(ctx, validMessages)
	if err != nil {
		// 摘要生成失败，但不阻止整个流程
		lastRound = ""
	}

	// 业务规则 3: 整合长期记忆（只有当前轮有内容时才整合）
	if lastRound != "" {
		longTerm, err := summarizer.ConsolidateMemory(ctx, m.longTermMemory, validMessages)
		if err == nil {
			m.longTermMemory = longTerm
		}
		// 失败时保持原有长期记忆不变
	}

	// 更新状态（内存操作）
	m.lastRoundMemory = lastRound
	m.updatedAt = time.Now()

	return nil
	// 注意：这里不调用 Repository.Save()，由 Usecase 负责持久化
}

// BuildEnrichedPrompt 构建包含记忆的系统提示词
// 纯内存操作，不调用数据库
func (m *Memory) BuildEnrichedPrompt(basePrompt, timezone string) string {
	// 业务规则：新用户（无历史记忆）只返回基础提示词
	if m.longTermMemory == "" {
		return basePrompt
	}

	// 有记忆，将记忆注入到提示词
	var sb strings.Builder
	sb.WriteString(basePrompt)
	sb.WriteString("\n\n【用户记忆】\n")
	sb.WriteString(m.longTermMemory)

	if m.lastRoundMemory != "" {
		sb.WriteString("\n\n【上次对话】\n")
		sb.WriteString(m.lastRoundMemory)
	}

	sb.WriteString(fmt.Sprintf("\n\n【当前时间】\n%s", timezone))

	return sb.String()
}

// CanGreet 判断是否应该打招呼（业务规则）
// 纯内存判断，不查询数据库
func (m *Memory) CanGreet() bool {
	// 业务规则：只有存在上次对话记忆时才主动打招呼
	return m.lastRoundMemory != ""
}

// GetGreetingContext 获取打招呼上下文
func (m *Memory) GetGreetingContext() string {
	if !m.CanGreet() {
		return ""
	}
	return m.lastRoundMemory
}

// ========== 领域不变式（业务约束验证）==========

// Validate 验证领域对象完整性
// 纯逻辑判断，不访问数据库
func (m *Memory) Validate() error {
	// 业务规则 1：记忆必须关联用户
	if m.userID == uuid.Nil {
		return ErrInvalidUser
	}

	// 业务规则 2：记忆必须关联角色
	if m.characterID == uuid.Nil {
		return ErrInvalidCharacter
	}

	// 业务规则 3：长期记忆不能超过 10KB
	if len(m.longTermMemory) > 10*1024 {
		return ErrMemoryTooLarge
	}

	// 业务规则 4：最近一轮记忆不能超过 5KB
	if len(m.lastRoundMemory) > 5*1024 {
		return ErrMemoryTooLarge
	}

	return nil
}

// ========== 私有辅助方法（封装实现细节）==========

// filterValidMessages 过滤无效消息
// 业务规则：只保留用户和助手的对话消息，移除 system prompt 和 vision 消息
func (m *Memory) filterValidMessages(
	messages []openai.ChatCompletionMessageParamUnion,
) []openai.ChatCompletionMessageParamUnion {
	var valid []openai.ChatCompletionMessageParamUnion
	for _, msg := range messages {
		// 移除 system 消息
		if msg.OfSystem != nil {
			continue
		}
		// 移除 vision 消息（assistant 消息中以 [Vision] 开头的）
		if msg.OfAssistant != nil {
			content := msg.OfAssistant.Content
			if content.OfString.Valid() {
				if strings.HasPrefix(content.OfString.Value, "[Vision]") {
					continue
				}
			}
		}
		// 保留其他消息（user、assistant）
		valid = append(valid, msg)
	}
	return valid
}
