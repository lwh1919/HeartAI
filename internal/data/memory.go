package data

import (
	"context"
	"fmt"

	"demo/internal/biz/domain/core/memory"
	"demo/internal/biz/repo"
	"demo/internal/data/ent"
	"demo/internal/data/ent/character"
	"demo/internal/data/ent/memorybank"
	"demo/internal/data/ent/user"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
)

// MemoryRepository 实现 repo.MemoryRepo 接口
// 职责：
// 1. 封装 Ent 查询逻辑（Where 条件构建）
// 2. PO（ent.MemoryBank）与 DO（memory.Memory）转换
// 3. 事务支持
// 设计原则：只负责数据持久化，不包含业务逻辑
type MemoryRepository struct {
	data *Data
}

// NewMemoryRepository 创建 Memory Repository
func NewMemoryRepository(data *Data) repo.MemoryRepo {
	return &MemoryRepository{data: data}
}

// Get 获取记忆（单一职责：查询）
// 如果不存在，返回空的 Memory 对象（不返回 nil）
func (r *MemoryRepository) Get(
	ctx context.Context,
	userID, characterID uuid.UUID,
) (*memory.Memory, error) {
	// 1. Ent 查询（PO - Persistent Object）
	// 预加载 edges 以便访问 user_id 和 character_id
	po, err := r.data.DB().MemoryBank.Query().
		Where(
			memorybank.HasUserWith(user.ID(userID)),
			memorybank.HasCharacterWith(character.ID(characterID)),
		).
		WithUser().      // 预加载 User edge
		WithCharacter(). // 预加载 Character edge
		Only(ctx)

	// 2. 处理不存在的情况（返回空领域对象）
	if ent.IsNotFound(err) {
		r.data.Logger().DebugContext(ctx, "Memory not found, returning empty memory",
			"user_id", userID.String(),
			"character_id", characterID.String())
		return memory.NewEmptyMemory(userID, characterID), nil
	}

	if err != nil {
		return nil, fmt.Errorf("query memory: %w", err)
	}

	// 3. PO 转 DO（Domain Object）
	return r.poToDomain(po, userID, characterID), nil
}

// Save 保存记忆（Upsert 语义）
// DO 转 PO + Upsert 操作
func (r *MemoryRepository) Save(ctx context.Context, mem *memory.Memory) error {
	// 1. 验证领域不变式（在持久化前验证）
	if err := mem.Validate(); err != nil {
		return fmt.Errorf("validate memory: %w", err)
	}

	// 2. Upsert 操作（存在则更新，不存在则创建）
	err := r.data.DB().MemoryBank.
		Create().
		SetID(mem.ID()).
		SetUserID(mem.UserID()).
		SetCharacterID(mem.CharacterID()).
		SetSummaryMemories(mem.LongTermMemory()).
		SetSummaryLastRound(mem.LastRoundMemory()).
		SetUpdatedAt(mem.UpdatedAt()).
		OnConflict(
			// 冲突条件：user + character（唯一索引，注意：Ent 边的 StorageKey 定义的列名）
			sql.ConflictColumns("user", "character"),
		).
		UpdateNewValues().
		Exec(ctx)

	if err != nil {
		return fmt.Errorf("upsert memory: %w", err)
	}

	r.data.Logger().DebugContext(ctx, "Memory saved",
		"id", mem.ID().String(),
		"user_id", mem.UserID().String(),
		"character_id", mem.CharacterID().String())

	return nil
}

// List 列表查询（支持分页和过滤）
func (r *MemoryRepository) List(
	ctx context.Context,
	filters repo.MemoryListFilters,
) ([]*memory.Memory, int, error) {
	query := r.data.DB().MemoryBank.Query()

	// 动态组装查询条件（开闭原则：扩展查询条件不修改现有代码）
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
		return nil, 0, fmt.Errorf("count memories: %w", err)
	}

	// 分页
	if filters.PageSize > 0 {
		query = query.Limit(filters.PageSize)
		if filters.Page > 0 {
			query = query.Offset((filters.Page - 1) * filters.PageSize)
		}
	}

	// 默认按更新时间降序
	query = query.Order(memorybank.ByUpdatedAt(sql.OrderDesc()))

	// 预加载 edges
	query = query.WithUser().WithCharacter()

	// 执行查询
	pos, err := query.All(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("list memories: %w", err)
	}

	// PO 列表转 DO 列表
	domains := make([]*memory.Memory, len(pos))
	for i, po := range pos {
		// 从 edges 获取 ID（已预加载）
		userID := po.Edges.User.ID
		characterID := po.Edges.Character.ID
		domains[i] = r.poToDomain(po, userID, characterID)
	}

	return domains, total, nil
}

// ========== PO ↔ DO 转换（数据层职责）==========

// poToDomain PO（Ent实体）→ DO（领域对象）
// 职责：将持久化对象转换为富领域对象
func (r *MemoryRepository) poToDomain(po *ent.MemoryBank, userID, characterID uuid.UUID) *memory.Memory {
	return memory.NewMemory(
		po.ID,
		userID,
		characterID,
		po.SummaryMemories,
		po.SummaryLastRound,
		po.UpdatedAt,
	)
}
