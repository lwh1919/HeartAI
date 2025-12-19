package character

import (
	"context"
	"log/slog"

	"demo/ent"
	"demo/internal/models/characters"

	"github.com/google/uuid"
)

// CharacterService 角色服务层
// 封装业务逻辑，依赖 CharacterModel（数据层）
type CharacterService struct {
	model  *characters.CharacterModel
	logger *slog.Logger
}

// NewCharacterService 创建 CharacterService
func NewCharacterService(model *characters.CharacterModel, logger *slog.Logger) *CharacterService {
	return &CharacterService{
		model:  model,
		logger: logger,
	}
}

// GetByID 获取角色（默认排除软删除）
func (s *CharacterService) GetByID(ctx context.Context, id uuid.UUID) (*ent.Character, error) {
	return s.model.Get(ctx, characters.GetFilters{
		ID:             id,
		IncludeDeleted: false, // 业务决策：普通查询不包含已删除
	})
}

// GetByIDIncludeDeleted 获取角色（包含软删除，用于管理后台）
func (s *CharacterService) GetByIDIncludeDeleted(ctx context.Context, id uuid.UUID) (*ent.Character, error) {
	return s.model.Get(ctx, characters.GetFilters{
		ID:             id,
		IncludeDeleted: true,
	})
}

// List 列表查询角色
func (s *CharacterService) List(ctx context.Context, name string, limit, offset int) ([]*ent.Character, int, error) {
	chars, err := s.model.List(ctx, characters.ListFilters{
		Name:           name,
		IncludeDeleted: false,
		Limit:          limit,
		Offset:         offset,
	})
	if err != nil {
		return nil, 0, err
	}

	total, err := s.model.Count(ctx, characters.ListFilters{
		Name:           name,
		IncludeDeleted: false,
	})
	if err != nil {
		return chars, 0, err
	}

	return chars, total, nil
}

// Create 创建角色
func (s *CharacterService) Create(ctx context.Context, name, description, systemPrompt string) (*ent.Character, error) {
	return s.model.Create(ctx, characters.CreateParams{
		Name:         name,
		Description:  description,
		SystemPrompt: systemPrompt,
	})
}

// Delete 软删除角色
func (s *CharacterService) Delete(ctx context.Context, id uuid.UUID) error {
	return s.model.Delete(ctx, id)
}
