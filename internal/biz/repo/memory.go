package repo

import (
	"context"

	"demo/internal/biz/domain/core/memory"

	"github.com/google/uuid"
)

// MemoryRepo 记忆仓库接口（在 biz 层定义，data 层实现）
// 依赖倒置原则：高层模块定义接口，低层模块实现接口
type MemoryRepo interface {
	// Get 获取记忆（返回领域对象）
	// 如果不存在，返回空的 Memory 对象（不返回 nil）
	Get(ctx context.Context, userID, characterID uuid.UUID) (*memory.Memory, error)

	// Save 保存记忆（接收领域对象）
	// Upsert 语义：存在则更新，不存在则创建
	Save(ctx context.Context, mem *memory.Memory) error

	// List 列表查询
	List(ctx context.Context, filters MemoryListFilters) ([]*memory.Memory, int, error)
}

// MemoryListFilters 列表查询过滤器
type MemoryListFilters struct {
	UserID       uuid.UUID
	CharacterID  uuid.UUID
	CharacterIDs []uuid.UUID
	Page         int
	PageSize     int
}
