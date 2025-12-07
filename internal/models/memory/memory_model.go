package memory

import (
	"context"
	"log/slog"

	"demo/ent"
	"demo/ent/character"
	"demo/ent/memorybank"
	"demo/ent/user"

	"github.com/google/uuid"
)

type MemoryModel struct {
	client *ent.Client
	logger *slog.Logger
}

func NewMemoryModel(client *ent.Client, logger *slog.Logger) *MemoryModel {
	return &MemoryModel{
		client: client,
		logger: logger,
	}
}

type GetMemoryParams struct {
	UserID      uuid.UUID
	CharacterID uuid.UUID
}

// GetMemory 获取记忆（如果不存在返回 nil）
func (m *MemoryModel) GetMemory(ctx context.Context, params GetMemoryParams) (*ent.MemoryBank, error) {
	memoryBank, err := m.client.MemoryBank.Query().
		Where(
			memorybank.HasUserWith(user.ID(params.UserID)),
			memorybank.HasCharacterWith(character.ID(params.CharacterID)),
		).
		Only(ctx)

	if err != nil {
		if ent.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}

	return memoryBank, nil
}

type UpsertMemoryParams struct {
	UserID           uuid.UUID
	CharacterID      uuid.UUID
	Summary          string
	LastRoundSummary string
}

// UpsertMemory 创建或更新记忆
func (m *MemoryModel) UpsertMemory(ctx context.Context, params UpsertMemoryParams) error {
	if params.UserID == uuid.Nil || params.CharacterID == uuid.Nil {
		m.logger.WarnContext(ctx, "UpsertMemory: userID or characterID is nil, skipping",
			slog.String("user_id", params.UserID.String()),
			slog.String("character_id", params.CharacterID.String()))
		return nil
	}

	if params.Summary == "" && params.LastRoundSummary == "" {
		m.logger.WarnContext(ctx, "UpsertMemory: summary and last round summary are empty, skipping")
		return nil
	}

	create := m.client.MemoryBank.Create().
		SetUserID(params.UserID).
		SetCharacterID(params.CharacterID)

	if params.Summary != "" {
		create.SetSummaryMemories(params.Summary)
	}

	if params.LastRoundSummary != "" {
		create.SetSummaryLastRound(params.LastRoundSummary)
	}

	err := create.
		OnConflictColumns(
			memorybank.CharacterColumn,
			memorybank.UserColumn,
		).
		UpdateNewValues().
		Exec(ctx)

	return err
}
