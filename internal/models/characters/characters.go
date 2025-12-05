package characters

import (
	"context"
	"fmt"

	"demo/ent"
	"demo/ent/character"

	"github.com/google/uuid"
)

// CharacterModel 角色数据访问层
// 封装所有与 Character 表相关的数据库操作
// 职责：
//   - 提供类型安全的数据访问接口
//   - 处理软删除过滤
//   - 统一错误处理
//   - 查询逻辑复用
type CharacterModel struct {
	db *ent.Client
}

// NewCharacterModel 创建 CharacterModel
func NewCharacterModel(db *ent.Client) *CharacterModel {
	return &CharacterModel{db: db}
}

// Get 获取角色（自动过滤软删除）
//
// 参数：
//   - ctx: 上下文
//   - id: 角色 UUID
//
// 返回：
//   - *ent.Character: 角色实体
//   - error: 错误信息（NotFound 或其他数据库错误）
func (m *CharacterModel) Get(ctx context.Context, id uuid.UUID) (*ent.Character, error) {
	char, err := m.db.Character.
		Query().
		Where(
			character.IDEQ(id),
			character.DeletedAtIsNil(), // 自动过滤软删除
		).
		Only(ctx)

	if err != nil {
		if ent.IsNotFound(err) {
			return nil, fmt.Errorf("character not found: %s", id)
		}
		return nil, fmt.Errorf("failed to query character: %w", err)
	}

	return char, nil
}

// TODO(future): 如果需要 REST API 或 Console 管理功能，可以扩展：
// - Create(ctx, req) - 创建角色
// - Update(ctx, id, req) - 更新角色
// - Delete(ctx, id) - 软删除角色
// - List(ctx, filters) - 列表查询（分页、过滤、排序）
//
// 参考 backend-ng/internal/models/characters/characters.go 的完整实现
