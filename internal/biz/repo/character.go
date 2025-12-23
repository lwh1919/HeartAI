package repo

import (
	"context"

	"demo/internal/biz/domain/supporting/character"

	"github.com/google/uuid"
)

// CharacterRepo 角色仓库接口（在 biz 层定义，data 层实现）
type CharacterRepo interface {
	// Get 获取角色
	Get(ctx context.Context, id uuid.UUID, includeDeleted bool) (*character.Character, error)

	// GetByUserAndID 获取指定用户的角色（权限校验）
	GetByUserAndID(ctx context.Context, userID, characterID uuid.UUID) (*character.Character, error)

	// List 列表查询
	List(ctx context.Context, filters CharacterListFilters) ([]*character.Character, int, error)

	// Create 创建角色
	Create(ctx context.Context, char *character.Character) error

	// Update 更新角色
	Update(ctx context.Context, char *character.Character) error

	// Delete 删除角色（软删除）
	Delete(ctx context.Context, id uuid.UUID) error
}

// CharacterListFilters 列表查询过滤器
type CharacterListFilters struct {
	Name           string
	CreatedBy      uuid.UUID
	IncludeDeleted bool
	Page           int
	PageSize       int
}
