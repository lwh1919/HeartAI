package usecase

import (
	"context"
	"fmt"
	"log/slog"

	"demo/internal/biz/domain/character"
	"demo/internal/biz/domain/memory"
	"demo/internal/biz/repo"

	"github.com/google/uuid"
)

// CharacterUsecase 角色用例（应用服务）
// 职责：编排 Character 领域对象和 Repository
type CharacterUsecase struct {
	repo       repo.CharacterRepo
	memoryRepo repo.MemoryRepo
	logger     *slog.Logger
}

// NewCharacterUsecase 创建 Character 用例
func NewCharacterUsecase(
	characterRepo repo.CharacterRepo,
	memoryRepo repo.MemoryRepo,
	logger *slog.Logger,
) *CharacterUsecase {
	return &CharacterUsecase{
		repo:       characterRepo,
		memoryRepo: memoryRepo,
		logger:     logger,
	}
}

// CreateCharacterParams 创建角色参数
type CreateCharacterParams struct {
	Name         string
	Description  string
	SystemPrompt string
	Language     string
	Scene        []string
	AIConfig     *character.AIConfig
	CreatedBy    uuid.UUID
}

// UpdateCharacterParams 更新角色参数
type UpdateCharacterParams struct {
	Name         string
	Description  string
	SystemPrompt string
	Language     string
	Scene        []string
	AIConfig     *character.AIConfig
}

// CharacterDetail 角色详情（包含关联数据）
type CharacterDetail struct {
	Character   *character.Character
	MemoryBanks []*memory.Memory // 关联的记忆（可选）
	MemoryCount int              // 记忆数量
}

// CreateCharacter 创建角色（用例方法）
func (uc *CharacterUsecase) CreateCharacter(
	ctx context.Context,
	params CreateCharacterParams,
) (*character.Character, error) {
	// 1. 创建领域对象（使用工厂方法）
	char := character.NewCharacterForCreate(
		params.Name,
		params.Description,
		params.SystemPrompt,
		params.Language,
		params.Scene,
		params.AIConfig,
		params.CreatedBy,
	)

	// 2. 验证领域不变式（在领域对象内）
	if err := char.Validate(); err != nil {
		return nil, fmt.Errorf("validate character: %w", err)
	}

	// 3. 持久化（通过 Repository）
	if err := uc.repo.Create(ctx, char); err != nil {
		return nil, fmt.Errorf("create character: %w", err)
	}

	uc.logger.InfoContext(ctx, "Character created",
		"id", char.ID().String(),
		"name", char.Name(),
		"created_by", char.CreatedBy().String())

	return char, nil
}

// UpdateCharacter 更新角色（用例方法）
func (uc *CharacterUsecase) UpdateCharacter(
	ctx context.Context,
	id uuid.UUID,
	userID uuid.UUID,
	params UpdateCharacterParams,
) (*character.Character, error) {
	// 1. 加载聚合根
	char, err := uc.repo.Get(ctx, id, false)
	if err != nil {
		return nil, fmt.Errorf("get character: %w", err)
	}

	// 2. 权限校验（业务规则）
	if !char.IsOwnedBy(userID) {
		return nil, character.ErrCharacterPermissionDenied
	}

	// 3. 调用领域对象方法（业务逻辑在领域对象内）
	if err := char.UpdateProfile(params.Name, params.Description, params.SystemPrompt); err != nil {
		return nil, fmt.Errorf("update profile: %w", err)
	}

	if err := char.UpdateLanguage(params.Language); err != nil {
		return nil, fmt.Errorf("update language: %w", err)
	}

	char.UpdateScene(params.Scene)

	if params.AIConfig != nil {
		if err := char.UpdateAIConfig(params.AIConfig); err != nil {
			return nil, fmt.Errorf("update ai config: %w", err)
		}
	}

	// 4. 持久化
	if err := uc.repo.Update(ctx, char); err != nil {
		return nil, fmt.Errorf("update character: %w", err)
	}

	uc.logger.InfoContext(ctx, "Character updated",
		"id", char.ID().String(),
		"name", char.Name())

	return char, nil
}

// GetCharacterDetail 获取角色详情（查询用例）
// 包含关联的记忆数据（应用层编排）
func (uc *CharacterUsecase) GetCharacterDetail(
	ctx context.Context,
	id uuid.UUID,
	userID uuid.UUID,
	includeMemories bool,
) (*CharacterDetail, error) {
	// 1. 加载角色
	char, err := uc.repo.Get(ctx, id, false)
	if err != nil {
		return nil, fmt.Errorf("get character: %w", err)
	}

	// 2. 权限校验（可选：根据业务需求决定是否只允许创建者查看）
	// 这里暂时允许所有人查看，如需限制可取消注释
	// if !char.IsOwnedBy(userID) {
	//     return nil, character.ErrCharacterPermissionDenied
	// }

	// 3. 构建详情
	detail := &CharacterDetail{
		Character:   char,
		MemoryBanks: nil,
		MemoryCount: 0,
	}

	// 4. 应用层编排：获取关联的记忆数据（如果需要）
	if includeMemories {
		memories, total, err := uc.memoryRepo.List(ctx, repo.MemoryListFilters{
			CharacterID: id,
			Page:        1,
			PageSize:    100,
		})
		if err != nil {
			// 记忆查询失败不影响角色查询，只记录警告
			uc.logger.WarnContext(ctx, "Failed to list memories for character",
				"character_id", id.String(),
				"error", err.Error())
		} else {
			detail.MemoryBanks = memories
			detail.MemoryCount = total
		}
	}

	return detail, nil
}

// GetByID 获取角色（简单查询）
func (uc *CharacterUsecase) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (*character.Character, error) {
	char, err := uc.repo.Get(ctx, id, false)
	if err != nil {
		return nil, fmt.Errorf("get character: %w", err)
	}

	return char, nil
}

// ListCharacters 列表查询（用例方法）
func (uc *CharacterUsecase) ListCharacters(
	ctx context.Context,
	filters repo.CharacterListFilters,
) ([]*character.Character, int, error) {
	characters, total, err := uc.repo.List(ctx, filters)
	if err != nil {
		return nil, 0, fmt.Errorf("list characters: %w", err)
	}

	return characters, total, nil
}

// DeleteCharacter 删除角色（用例方法）
// 软删除，只有创建者可以删除
func (uc *CharacterUsecase) DeleteCharacter(
	ctx context.Context,
	id, userID uuid.UUID,
) error {
	// 1. 加载聚合根
	char, err := uc.repo.Get(ctx, id, false)
	if err != nil {
		return fmt.Errorf("get character: %w", err)
	}

	// 2. 权限校验（业务规则：只有创建者可以删除）
	if !char.IsOwnedBy(userID) {
		return character.ErrCharacterPermissionDenied
	}

	// 3. 调用领域对象方法（业务逻辑）
	if err := char.SoftDelete(); err != nil {
		return fmt.Errorf("soft delete: %w", err)
	}

	// 4. 持久化
	if err := uc.repo.Update(ctx, char); err != nil {
		return fmt.Errorf("update character: %w", err)
	}

	uc.logger.InfoContext(ctx, "Character deleted",
		"id", char.ID().String(),
		"name", char.Name())

	return nil
}

// RestoreCharacter 恢复已删除的角色（用例方法）
func (uc *CharacterUsecase) RestoreCharacter(
	ctx context.Context,
	id, userID uuid.UUID,
) error {
	// 1. 加载聚合根（包含已删除）
	char, err := uc.repo.Get(ctx, id, true)
	if err != nil {
		return fmt.Errorf("get character: %w", err)
	}

	// 2. 权限校验
	if !char.IsOwnedBy(userID) {
		return character.ErrCharacterPermissionDenied
	}

	// 3. 调用领域对象方法
	if err := char.Restore(); err != nil {
		return fmt.Errorf("restore: %w", err)
	}

	// 4. 持久化
	if err := uc.repo.Update(ctx, char); err != nil {
		return fmt.Errorf("update character: %w", err)
	}

	uc.logger.InfoContext(ctx, "Character restored",
		"id", char.ID().String(),
		"name", char.Name())

	return nil
}
