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
	IncludeDeleted bool      // 是否包含软删除记录（默认 false）
}

// Get 获取单个角色
// 根据 filters 动态组装查询条件
func (m *CharacterModel) Get(ctx context.Context, filters GetFilters) (*ent.Character, error) {
	conditions := m.buildConditions(filters.ID, filters.Name, filters.IncludeDeleted)

	return m.db.Character.Query().
		Where(conditions...).
		Only(ctx)
}

// ========== List 列表查询 ==========

// ListFilters 列表查询过滤条件
type ListFilters struct {
	IDs            []uuid.UUID // 按多个 ID 查询
	Name           string      // 按名称模糊匹配
	Language       string      // 按语言筛选
	IncludeDeleted bool        // 是否包含软删除记录
	Limit          int         // 分页大小
	Offset         int         // 分页偏移
}

// List 列表查询
// 返回：角色列表、总数、错误
func (m *CharacterModel) List(ctx context.Context, filters ListFilters) ([]*ent.Character, int, error) {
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
	if !filters.IncludeDeleted {
		query = query.Where(character.DeletedAtIsNil())
	}

	// 先统计总数（用于分页）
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

	// 默认按创建时间降序
	query = query.Order(character.ByCreatedAt())

	chars, err := query.All(ctx)
	return chars, total, err
}

// ========== Create ==========

// CreateParams 创建角色参数
type CreateParams struct {
	Name         string
	Description  string
	SystemPrompt string
	Language     string
}

// Create 创建角色
func (m *CharacterModel) Create(ctx context.Context, params CreateParams) (*ent.Character, error) {
	builder := m.db.Character.Create().
		SetName(params.Name)

	if params.Description != "" {
		builder = builder.SetDescription(params.Description)
	}
	if params.SystemPrompt != "" {
		builder = builder.SetSystemPrompt(params.SystemPrompt)
	}
	if params.Language != "" {
		builder = builder.SetLanguage(character.Language(params.Language))
	}

	return builder.Save(ctx)
}

// ========== Update ==========

// UpdateParams 更新角色参数
type UpdateParams struct {
	Name         *string // nil 表示不更新
	Description  *string
	SystemPrompt *string
	Language     *string
}

// Update 更新角色
func (m *CharacterModel) Update(ctx context.Context, id uuid.UUID, params UpdateParams) (*ent.Character, error) {
	builder := m.db.Character.UpdateOneID(id)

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

// buildConditions 构建查询条件
func (m *CharacterModel) buildConditions(id uuid.UUID, name string, includeDeleted bool) []predicate.Character {
	var conditions []predicate.Character

	if id != uuid.Nil {
		conditions = append(conditions, character.IDEQ(id))
	}
	if name != "" {
		conditions = append(conditions, character.NameEQ(name))
	}
	if !includeDeleted {
		conditions = append(conditions, character.DeletedAtIsNil())
	}

	return conditions
}
