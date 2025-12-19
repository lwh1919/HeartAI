package memory

import (
	"context"
	"log/slog"

	"demo/ent"
	"demo/ent/character"
	"demo/ent/memorybank"
	"demo/ent/predicate"
	"demo/ent/user"

	"github.com/google/uuid"
)

// MemoryModel 记忆数据访问层
// 职责：无脑拼条件查询，不做业务判断
// 业务决策（如字段验证、是否报错）由 Service 层决定
type MemoryModel struct {
	client *ent.Client
	logger *slog.Logger
}

// NewMemoryModel 创建 MemoryModel
func NewMemoryModel(client *ent.Client, logger *slog.Logger) *MemoryModel {
	return &MemoryModel{
		client: client,
		logger: logger,
	}
}

// ========== Get 单条查询 ==========

// GetFilters 单条查询过滤条件
type GetFilters struct {
	ID          uuid.UUID // 按记忆 ID 查询
	UserID      uuid.UUID // 按用户 ID 查询
	CharacterID uuid.UUID // 按角色 ID 查询
}

// Get 获取单条记忆
// 根据 filters 动态组装查询条件
// 如果没有找到返回 nil, nil（由 Service 决定是否报错）
func (m *MemoryModel) Get(ctx context.Context, filters GetFilters) (*ent.MemoryBank, error) {
	conditions := m.buildConditions(filters)

	memoryBank, err := m.client.MemoryBank.Query().
		Where(conditions...).
		Only(ctx)

	if err != nil {
		if ent.IsNotFound(err) {
			return nil, nil // 不存在返回 nil，让 Service 决定如何处理
		}
		return nil, err
	}

	return memoryBank, nil
}

// ========== List 列表查询 ==========

// ListFilters 列表查询过滤条件
type ListFilters struct {
	UserID       uuid.UUID   // 按用户筛选
	CharacterID  uuid.UUID   // 按角色筛选
	CharacterIDs []uuid.UUID // 按多个角色筛选
	Limit        int         // 分页大小
	Offset       int         // 分页偏移
}

// List 列表查询
// 返回：记忆列表、总数、错误
func (m *MemoryModel) List(ctx context.Context, filters ListFilters) ([]*ent.MemoryBank, int, error) {
	query := m.client.MemoryBank.Query()

	// 动态组装条件
	if filters.UserID != uuid.Nil {
		query = query.Where(memorybank.HasUserWith(user.ID(filters.UserID)))
	}
	if filters.CharacterID != uuid.Nil {
		query = query.Where(memorybank.HasCharacterWith(character.ID(filters.CharacterID)))
	}
	if len(filters.CharacterIDs) > 0 {
		query = query.Where(memorybank.HasCharacterWith(character.IDIn(filters.CharacterIDs...)))
	}

	// 统计总数
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	// 分页
	if filters.Limit > 0 {
		query = query.Limit(filters.Limit)
	}
	if filters.Offset > 0 {
		query = query.Offset(filters.Offset)
	}

	// 默认按更新时间降序
	query = query.Order(memorybank.ByUpdatedAt())

	memories, err := query.All(ctx)
	return memories, total, err
}

// ========== Create ==========

// CreateParams 创建记忆参数
type CreateParams struct {
	UserID           uuid.UUID
	CharacterID      uuid.UUID
	SummaryMemories  string
	SummaryLastRound string
}

// Create 创建记忆
func (m *MemoryModel) Create(ctx context.Context, params CreateParams) (*ent.MemoryBank, error) {
	builder := m.client.MemoryBank.Create().
		SetUserID(params.UserID).
		SetCharacterID(params.CharacterID)

	if params.SummaryMemories != "" {
		builder = builder.SetSummaryMemories(params.SummaryMemories)
	}
	if params.SummaryLastRound != "" {
		builder = builder.SetSummaryLastRound(params.SummaryLastRound)
	}

	return builder.Save(ctx)
}

// ========== Update ==========

// UpdateParams 更新记忆参数
type UpdateParams struct {
	SummaryMemories  *string // nil 表示不更新
	SummaryLastRound *string
}

// Update 更新记忆
func (m *MemoryModel) Update(ctx context.Context, id uuid.UUID, params UpdateParams) (*ent.MemoryBank, error) {
	builder := m.client.MemoryBank.UpdateOneID(id)

	if params.SummaryMemories != nil {
		builder = builder.SetSummaryMemories(*params.SummaryMemories)
	}
	if params.SummaryLastRound != nil {
		builder = builder.SetSummaryLastRound(*params.SummaryLastRound)
	}

	return builder.Save(ctx)
}

// ========== Upsert ==========

// UpsertParams 创建或更新记忆参数
type UpsertParams struct {
	UserID           uuid.UUID
	CharacterID      uuid.UUID
	SummaryMemories  string
	SummaryLastRound string
}

// Upsert 创建或更新记忆（原子操作）
// 注意：调用方需确保 UserID 和 CharacterID 非空
func (m *MemoryModel) Upsert(ctx context.Context, params UpsertParams) error {
	create := m.client.MemoryBank.Create().
		SetUserID(params.UserID).
		SetCharacterID(params.CharacterID)

	if params.SummaryMemories != "" {
		create = create.SetSummaryMemories(params.SummaryMemories)
	}
	if params.SummaryLastRound != "" {
		create = create.SetSummaryLastRound(params.SummaryLastRound)
	}

	return create.
		OnConflictColumns(
			memorybank.CharacterColumn,
			memorybank.UserColumn,
		).
		UpdateNewValues().
		Exec(ctx)
}

// ========== 便捷查询方法 ==========

// ListByCharacter 获取某个角色的所有记忆（包含用户信息）
func (m *MemoryModel) ListByCharacter(ctx context.Context, characterID uuid.UUID) ([]*ent.MemoryBank, error) {
	return m.client.MemoryBank.Query().
		Where(memorybank.HasCharacterWith(character.IDEQ(characterID))).
		WithCharacter().
		WithUser().
		Order(memorybank.ByUpdatedAt()).
		All(ctx)
}

// ========== Delete ==========

// Delete 硬删除记忆（MemoryBank schema 没有 deleted_at 字段）
func (m *MemoryModel) Delete(ctx context.Context, id uuid.UUID) error {
	return m.client.MemoryBank.DeleteOneID(id).Exec(ctx)
}

// DeleteByFilters 按条件硬删除
func (m *MemoryModel) DeleteByFilters(ctx context.Context, filters GetFilters) (int, error) {
	conditions := m.buildConditions(filters)

	return m.client.MemoryBank.Delete().
		Where(conditions...).
		Exec(ctx)
}

// ========== 辅助方法 ==========

// buildConditions 构建查询条件
func (m *MemoryModel) buildConditions(filters GetFilters) []predicate.MemoryBank {
	var conditions []predicate.MemoryBank

	if filters.ID != uuid.Nil {
		conditions = append(conditions, memorybank.IDEQ(filters.ID))
	}
	if filters.UserID != uuid.Nil {
		conditions = append(conditions, memorybank.HasUserWith(user.ID(filters.UserID)))
	}
	if filters.CharacterID != uuid.Nil {
		conditions = append(conditions, memorybank.HasCharacterWith(character.ID(filters.CharacterID)))
	}

	return conditions
}
