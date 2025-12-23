package data

import (
	"context"
	"fmt"
	"time"

	domainchar "demo/internal/biz/domain/supporting/character"
	"demo/internal/biz/repo"
	"demo/internal/data/ent"
	"demo/internal/data/ent/character"
	"demo/internal/data/ent/predicate"
	"demo/internal/data/ent/user"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
)

// CharacterRepository 实现 repo.CharacterRepo 接口
// 职责：封装 Character 的 Ent 查询，PO ↔ DO 转换
type CharacterRepository struct {
	data *Data
}

// NewCharacterRepository 创建 Character Repository
func NewCharacterRepository(data *Data) repo.CharacterRepo {
	return &CharacterRepository{data: data}
}

// Get 获取角色
func (r *CharacterRepository) Get(
	ctx context.Context,
	id uuid.UUID,
	includeDeleted bool,
) (*domainchar.Character, error) {
	query := r.data.DB().Character.Query().
		Where(character.ID(id)).
		WithCreator() // 预加载创建者

	// 软删除过滤
	if !includeDeleted {
		query = query.Where(character.DeletedAtIsNil())
	}

	po, err := query.Only(ctx)
	if ent.IsNotFound(err) {
		return nil, domainchar.ErrCharacterNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query character: %w", err)
	}

	return r.poToDomain(po), nil
}

// GetByUserAndID 获取指定用户的角色（权限校验）
func (r *CharacterRepository) GetByUserAndID(
	ctx context.Context,
	userID, characterID uuid.UUID,
) (*domainchar.Character, error) {
	po, err := r.data.DB().Character.Query().
		Where(
			character.ID(characterID),
			character.HasCreatorWith(user.ID(userID)), // 权限校验
			character.DeletedAtIsNil(),                // 排除已删除
		).
		WithCreator().
		Only(ctx)

	if ent.IsNotFound(err) {
		return nil, domainchar.ErrCharacterNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query character: %w", err)
	}

	return r.poToDomain(po), nil
}

// List 列表查询
func (r *CharacterRepository) List(
	ctx context.Context,
	filters repo.CharacterListFilters,
) ([]*domainchar.Character, int, error) {
	query := r.data.DB().Character.Query()

	// 动态组装查询条件
	conditions := r.buildConditions(filters)
	if len(conditions) > 0 {
		query = query.Where(conditions...)
	}

	// 统计总数
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("count characters: %w", err)
	}

	// 分页
	if filters.PageSize > 0 {
		query = query.Limit(filters.PageSize)
		if filters.Page > 0 {
			query = query.Offset((filters.Page - 1) * filters.PageSize)
		}
	}

	// 默认按创建时间降序
	query = query.Order(character.ByCreatedAt(sql.OrderDesc()))

	// 预加载创建者
	query = query.WithCreator()

	// 执行查询
	pos, err := query.All(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("list characters: %w", err)
	}

	// PO 列表转 DO 列表
	domains := make([]*domainchar.Character, len(pos))
	for i, po := range pos {
		domains[i] = r.poToDomain(po)
	}

	return domains, total, nil
}

// Create 创建角色
func (r *CharacterRepository) Create(ctx context.Context, char *domainchar.Character) error {
	// 验证领域不变式
	if err := char.Validate(); err != nil {
		return fmt.Errorf("validate character: %w", err)
	}

	// DO 转 PO
	builder := r.data.DB().Character.Create().
		SetID(char.ID()).
		SetName(char.Name()).
		SetDescription(char.Description()).
		SetSystemPrompt(char.SystemPrompt()).
		SetLanguage(character.Language(char.Language())).
		SetCreatedBy(char.CreatedBy()).
		SetCreatedAt(char.CreatedAt()).
		SetUpdatedAt(char.UpdatedAt())

	// 设置可选字段
	if char.Scene() != nil {
		builder = builder.SetScene(char.Scene())
	}

	// 设置 AI 配置
	if char.AIConfig() != nil {
		builder = builder.
			SetBrain(char.AIConfig().Brain()).
			SetVoice(char.AIConfig().Voice()).
			SetEar(char.AIConfig().Ear()).
			SetEye(char.AIConfig().Eye())
	}

	err := builder.Exec(ctx)
	if err != nil {
		return fmt.Errorf("create character: %w", err)
	}

	r.data.Logger().DebugContext(ctx, "Character created",
		"id", char.ID().String(),
		"name", char.Name())

	return nil
}

// Update 更新角色
func (r *CharacterRepository) Update(ctx context.Context, char *domainchar.Character) error {
	// 验证领域不变式
	if err := char.Validate(); err != nil {
		return fmt.Errorf("validate character: %w", err)
	}

	// DO 转 PO
	builder := r.data.DB().Character.UpdateOneID(char.ID()).
		SetName(char.Name()).
		SetDescription(char.Description()).
		SetSystemPrompt(char.SystemPrompt()).
		SetLanguage(character.Language(char.Language())).
		SetScene(char.Scene()).
		SetUpdatedAt(char.UpdatedAt())

	// 设置 AI 配置
	if char.AIConfig() != nil {
		builder = builder.
			SetBrain(char.AIConfig().Brain()).
			SetVoice(char.AIConfig().Voice()).
			SetEar(char.AIConfig().Ear()).
			SetEye(char.AIConfig().Eye())
	}

	// 设置软删除状态
	if char.DeletedAt() != nil {
		builder = builder.SetDeletedAt(*char.DeletedAt())
	} else {
		builder = builder.ClearDeletedAt()
	}

	err := builder.Exec(ctx)
	if err != nil {
		return fmt.Errorf("update character: %w", err)
	}

	r.data.Logger().DebugContext(ctx, "Character updated",
		"id", char.ID().String(),
		"name", char.Name())

	return nil
}

// Delete 删除角色（软删除）
func (r *CharacterRepository) Delete(ctx context.Context, id uuid.UUID) error {
	// 注意：这里直接执行 SQL 更新，不加载领域对象
	// 如果需要业务规则验证，应该在 Usecase 中先 Get 再调用领域对象的 SoftDelete 方法
	now := time.Now()
	err := r.data.DB().Character.UpdateOneID(id).
		SetDeletedAt(now).
		Exec(ctx)

	if err != nil {
		return fmt.Errorf("delete character: %w", err)
	}

	r.data.Logger().DebugContext(ctx, "Character deleted", "id", id.String())
	return nil
}

// ========== 辅助方法 ==========

// buildConditions 构建查询条件（DRY 原则）
func (r *CharacterRepository) buildConditions(filters repo.CharacterListFilters) []predicate.Character {
	var conditions []predicate.Character

	// 名称模糊查询
	if filters.Name != "" {
		conditions = append(conditions, character.NameContains(filters.Name))
	}

	// 创建者筛选
	if filters.CreatedBy != uuid.Nil {
		conditions = append(conditions, character.HasCreatorWith(user.ID(filters.CreatedBy)))
	}

	// 软删除过滤
	if !filters.IncludeDeleted {
		conditions = append(conditions, character.DeletedAtIsNil())
	}

	return conditions
}

// ========== PO ↔ DO 转换 ==========

// poToDomain PO（Ent实体）→ DO（领域对象）
func (r *CharacterRepository) poToDomain(po *ent.Character) *domainchar.Character {
	// 构建 AI 配置值对象
	aiConfig := domainchar.NewAIConfig(
		po.Brain,
		po.Voice,
		po.Ear,
		po.Eye,
	)

	return domainchar.NewCharacter(
		po.ID,
		po.Name,
		po.Description,
		po.SystemPrompt,
		string(po.Language), // 枚举转字符串
		po.Scene,
		aiConfig,
		po.CreatedBy,
		po.DeletedAt,
		po.CreatedAt,
		po.UpdatedAt,
	)
}
