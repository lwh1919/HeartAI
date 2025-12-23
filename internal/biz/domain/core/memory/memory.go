package memory

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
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
	lastRoundSummary string, // 最近一轮对话摘要（由 Usecase 生成）
	consolidatedMemory string, // 整合后的长期记忆（由 Usecase 生成）
) {
	// 业务规则：只有当前轮有内容时才更新记忆
	if lastRoundSummary != "" {
		m.lastRoundMemory = lastRoundSummary
		if consolidatedMemory != "" {
			m.longTermMemory = consolidatedMemory
		}
	}

	// 更新状态（内存操作）
	m.updatedAt = time.Now()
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
