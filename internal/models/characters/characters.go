package characters

import (
	"context"
	"time"

	"demo/ent"
	"demo/ent/character"
	"demo/ent/predicate"

	"github.com/google/uuid"
)

// CharacterModel 角色数据访问层
// 职责：无脑拼条件查询，不做业务判断
// 业务决策（如是否过滤软删除）由 Service 层决定
type CharacterModel struct {
	db *ent.Client
}

// NewCharacterModel 创建 CharacterModel
func NewCharacterModel(db *ent.Client) *CharacterModel {
	return &CharacterModel{db: db}
}

// ========== Get 单条查询 ==========

// GetFilters 单条查询过滤条件
type GetFilters struct {
	ID             uuid.UUID // 按 ID 查询
	Name           string    // 按名称精确匹配
	CreatedBy      uuid.UUID // 按创建者过滤
	IncludeDeleted bool      // 是否包含软删除记录（默认 false）
}

// Get 获取单个角色
// 根据 filters 动态组装查询条件
func (m *CharacterModel) Get(ctx context.Context, filters GetFilters) (*ent.Character, error) {
	conditions := m.buildGetConditions(filters)

	char, err := m.db.Character.Query().
		Where(conditions...).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return char, nil
}

// ========== List 列表查询 ==========

// ListFilters 列表查询过滤条件
type ListFilters struct {
	IDs            []uuid.UUID // 按多个 ID 查询
	Name           string      // 按名称模糊匹配
	Language       string      // 按语言筛选
	CreatedBy      uuid.UUID   // 按创建者过滤
	IncludeDeleted bool        // 是否包含软删除记录
	Limit          int         // 分页大小
	Offset         int         // 分页偏移
}

// List 列表查询
func (m *CharacterModel) List(ctx context.Context, filters ListFilters) ([]*ent.Character, error) {
	query := m.db.Character.Query()

	// 动态组装条件
	if len(filters.IDs) > 0 {
		query = query.Where(character.IDIn(filters.IDs...))
	}
	if filters.Name != "" {
		query = query.Where(character.NameContainsFold(filters.Name))
	}
	if filters.Language != "" {
		query = query.Where(character.LanguageEQ(character.Language(filters.Language)))
	}
	if filters.CreatedBy != uuid.Nil {
		query = query.Where(character.CreatedByEQ(filters.CreatedBy))
	}
	if !filters.IncludeDeleted {
		query = query.Where(character.DeletedAtIsNil())
	}

	// 分页
	if filters.Limit > 0 {
		query = query.Limit(filters.Limit)
	}
	if filters.Offset > 0 {
		query = query.Offset(filters.Offset)
	}

	// 默认按创建时间降序
	query = query.Order(character.ByCreatedAt())

	return query.All(ctx)
}

// Count 统计数量
func (m *CharacterModel) Count(ctx context.Context, filters ListFilters) (int, error) {
	query := m.db.Character.Query()

	if len(filters.IDs) > 0 {
		query = query.Where(character.IDIn(filters.IDs...))
	}
	if filters.Name != "" {
		query = query.Where(character.NameContainsFold(filters.Name))
	}
	if filters.Language != "" {
		query = query.Where(character.LanguageEQ(character.Language(filters.Language)))
	}
	if filters.CreatedBy != uuid.Nil {
		query = query.Where(character.CreatedByEQ(filters.CreatedBy))
	}
	if !filters.IncludeDeleted {
		query = query.Where(character.DeletedAtIsNil())
	}

	return query.Count(ctx)
}

// ========== Create ==========

// CreateParams 创建角色参数
type CreateParams struct {
	Name         string
	Description  string
	SystemPrompt string
	Language     string
	Scene        []string
	Brain        map[string]any
	Voice        map[string]any
	Ear          map[string]any
	Eye          map[string]any
	CreatedBy    uuid.UUID
}

// Create 创建角色
func (m *CharacterModel) Create(ctx context.Context, params CreateParams) (*ent.Character, error) {
	builder := m.db.Character.Create().
		SetName(params.Name).
		SetCreatedBy(params.CreatedBy)

	if params.Description != "" {
		builder = builder.SetDescription(params.Description)
	}
	if params.SystemPrompt != "" {
		builder = builder.SetSystemPrompt(params.SystemPrompt)
	}
	if params.Language != "" {
		builder = builder.SetLanguage(character.Language(params.Language))
	}
	if params.Scene != nil {
		builder = builder.SetScene(params.Scene)
	}
	if params.Brain != nil {
		builder = builder.SetBrain(params.Brain)
	}
	if params.Voice != nil {
		builder = builder.SetVoice(params.Voice)
	}
	if params.Ear != nil {
		builder = builder.SetEar(params.Ear)
	}
	if params.Eye != nil {
		builder = builder.SetEye(params.Eye)
	}

	return builder.Save(ctx)
}

// ========== Update ==========

// UpdateParams 更新角色参数
type UpdateParams struct {
	ID           uuid.UUID
	Name         *string // nil 表示不更新
	Description  *string
	SystemPrompt *string
	Language     *string
	Scene        []string
	Brain        *map[string]any
	Voice        *map[string]any
	Ear          *map[string]any
	Eye          *map[string]any
}

// Update 更新角色
func (m *CharacterModel) Update(ctx context.Context, params UpdateParams) (*ent.Character, error) {
	builder := m.db.Character.UpdateOneID(params.ID).
		SetUpdatedAt(time.Now())

	if params.Name != nil {
		builder = builder.SetName(*params.Name)
	}
	if params.Description != nil {
		builder = builder.SetDescription(*params.Description)
	}
	if params.SystemPrompt != nil {
		builder = builder.SetSystemPrompt(*params.SystemPrompt)
	}
	if params.Language != nil {
		builder = builder.SetLanguage(character.Language(*params.Language))
	}
	if params.Scene != nil {
		builder = builder.SetScene(params.Scene)
	}
	if params.Brain != nil {
		builder = builder.SetBrain(*params.Brain)
	}
	if params.Voice != nil {
		builder = builder.SetVoice(*params.Voice)
	}
	if params.Ear != nil {
		builder = builder.SetEar(*params.Ear)
	}
	if params.Eye != nil {
		builder = builder.SetEye(*params.Eye)
	}

	return builder.Save(ctx)
}

// ========== Delete ==========

// Delete 软删除角色
func (m *CharacterModel) Delete(ctx context.Context, id uuid.UUID) error {
	return m.db.Character.UpdateOneID(id).
		SetDeletedAt(time.Now()).
		Exec(ctx)
}

// ========== 辅助方法 ==========

// buildGetConditions 构建 Get 查询条件
func (m *CharacterModel) buildGetConditions(filters GetFilters) []predicate.Character {
	var conditions []predicate.Character

	if filters.ID != uuid.Nil {
		conditions = append(conditions, character.IDEQ(filters.ID))
	}
	if filters.Name != "" {
		conditions = append(conditions, character.NameEQ(filters.Name))
	}
	if filters.CreatedBy != uuid.Nil {
		conditions = append(conditions, character.CreatedByEQ(filters.CreatedBy))
	}
	if !filters.IncludeDeleted {
		conditions = append(conditions, character.DeletedAtIsNil())
	}

	return conditions
}
