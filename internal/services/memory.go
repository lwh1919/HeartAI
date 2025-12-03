package services

import (
	"context"
	"log/slog"

	"demo/ent"
	"demo/ent/memorybank"
	"demo/pkg/errors"

	"github.com/google/uuid"
)

// MemoryService 记忆管理服务
type MemoryService struct {
	db     *ent.Client
	logger *slog.Logger
}

// NewMemoryService 创建记忆服务
func NewMemoryService(db *ent.Client, logger *slog.Logger) *MemoryService {
	return &MemoryService{
		db:     db,
		logger: logger,
	}
}

// GetMemory 获取记忆
func (s *MemoryService) GetMemory(ctx context.Context, characterID, userID uuid.UUID) (*ent.MemoryBank, error) {
	// TODO: 实现获取记忆逻辑
	s.logger.Info("Getting memory",
		slog.String("character_id", characterID.String()),
		slog.String("user_id", userID.String()),
	)

	memory, err := s.db.MemoryBank.
		Query().
		Where(
			memorybank.CharacterID(characterID),
			memorybank.UserID(userID),
		).
		Only(ctx)

	if err != nil {
		if ent.IsNotFound(err) {
			// 如果记忆不存在，创建新的
			return s.createMemory(ctx, characterID, userID)
		}
		return nil, errors.Wrap(err, "GET_MEMORY_FAILED", "Failed to get memory")
	}

	return memory, nil
}

// createMemory 创建新的记忆
func (s *MemoryService) createMemory(ctx context.Context, characterID, userID uuid.UUID) (*ent.MemoryBank, error) {
	s.logger.Info("Creating new memory",
		slog.String("character_id", characterID.String()),
		slog.String("user_id", userID.String()),
	)

	memory, err := s.db.MemoryBank.
		Create().
		SetCharacterID(characterID).
		SetUserID(userID).
		SetSummaryMemories("").
		SetSummaryLastRound("").
		Save(ctx)

	if err != nil {
		return nil, errors.Wrap(err, "CREATE_MEMORY_FAILED", "Failed to create memory")
	}

	return memory, nil
}

// UpdateMemory 更新记忆
func (s *MemoryService) UpdateMemory(ctx context.Context, memoryID uuid.UUID, summaryMemories, summaryLastRound string) error {
	// TODO: 实现更新记忆逻辑
	s.logger.Info("Updating memory", slog.String("memory_id", memoryID.String()))

	_, err := s.db.MemoryBank.
		UpdateOneID(memoryID).
		SetSummaryMemories(summaryMemories).
		SetSummaryLastRound(summaryLastRound).
		Save(ctx)

	if err != nil {
		if ent.IsNotFound(err) {
			return errors.ErrMemoryNotFound
		}
		return errors.Wrap(err, "UPDATE_MEMORY_FAILED", "Failed to update memory")
	}

	s.logger.Info("Memory updated", slog.String("memory_id", memoryID.String()))
	return nil
}

// SummarizeLastRound 总结上一轮对话
// TODO: 调用 LLM 生成摘要
func (s *MemoryService) SummarizeLastRound(ctx context.Context, messages []string) (string, error) {
	// TODO: 实现 LLM 调用逻辑
	// 使用 demo.md 中定义的"上一轮对话记忆总结提示词"

	s.logger.Info("Summarizing last round", slog.Int("message_count", len(messages)))

	// 占位实现
	// 实际应该调用 LLM Provider 生成摘要
	if len(messages) == 0 {
		return "N/A", nil
	}

	// TODO: 构建提示词并调用 LLM
	// prompt := buildSummarizePrompt(messages)
	// summary := llm.Generate(ctx, prompt)

	return "TODO: 实现 LLM 摘要生成", nil
}

// ConsolidateMemory 巩固记忆
// TODO: 调用 LLM 合并新旧记忆
func (s *MemoryService) ConsolidateMemory(ctx context.Context, oldMemory string, newMessages []string) (string, error) {
	// TODO: 实现记忆巩固逻辑
	// 使用 demo.md 中定义的"LLM豆包"提示词

	s.logger.Info("Consolidating memory",
		slog.String("old_memory_preview", truncate(oldMemory, 50)),
		slog.Int("new_message_count", len(newMessages)),
	)

	// 占位实现
	// 实际应该调用 LLM Provider 合并记忆
	if len(newMessages) == 0 {
		return oldMemory, nil
	}

	// TODO: 构建提示词并调用 LLM
	// prompt := buildConsolidatePrompt(oldMemory, newMessages)
	// consolidatedMemory := llm.Generate(ctx, prompt)

	return "TODO: 实现记忆巩固逻辑", nil
}

// truncate 截断字符串
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
