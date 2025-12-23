package character

import (
	"time"

	"github.com/google/uuid"
)

// Character 角色聚合根（充血领域模型）
// 职责：封装角色相关的业务规则和行为
type Character struct {
	// 不可变标识
	id        uuid.UUID
	createdBy uuid.UUID

	// 可变状态
	name         string
	description  string
	systemPrompt string
	language     string
	scene        []string
	deletedAt    *time.Time

	// 值对象（不可变）
	aiConfig *AIConfig

	// 时间戳
	createdAt time.Time
	updatedAt time.Time
}

// NewCharacter 工厂方法（从数据库加载）
func NewCharacter(
	id uuid.UUID,
	name, description, systemPrompt, language string,
	scene []string,
	aiConfig *AIConfig,
	createdBy uuid.UUID,
	deletedAt *time.Time,
	createdAt, updatedAt time.Time,
) *Character {
	return &Character{
		id:           id,
		name:         name,
		description:  description,
		systemPrompt: systemPrompt,
		language:     language,
		scene:        scene,
		aiConfig:     aiConfig,
		createdBy:    createdBy,
		deletedAt:    deletedAt,
		createdAt:    createdAt,
		updatedAt:    updatedAt,
	}
}

// NewCharacterForCreate 创建新角色（工厂方法）
func NewCharacterForCreate(
	name, description, systemPrompt, language string,
	scene []string,
	aiConfig *AIConfig,
	createdBy uuid.UUID,
) *Character {
	now := time.Now()
	return &Character{
		id:           uuid.New(),
		name:         name,
		description:  description,
		systemPrompt: systemPrompt,
		language:     language,
		scene:        scene,
		aiConfig:     aiConfig,
		createdBy:    createdBy,
		deletedAt:    nil,
		createdAt:    now,
		updatedAt:    now,
	}
}

// ========== Getters（只读访问）==========

func (c *Character) ID() uuid.UUID        { return c.id }
func (c *Character) Name() string         { return c.name }
func (c *Character) Description() string  { return c.description }
func (c *Character) SystemPrompt() string { return c.systemPrompt }
func (c *Character) Language() string     { return c.language }
func (c *Character) Scene() []string {
	if c.scene == nil {
		return nil
	}
	result := make([]string, len(c.scene))
	copy(result, c.scene)
	return result
}
func (c *Character) AIConfig() *AIConfig   { return c.aiConfig }
func (c *Character) CreatedBy() uuid.UUID  { return c.createdBy }
func (c *Character) DeletedAt() *time.Time { return c.deletedAt }
func (c *Character) CreatedAt() time.Time  { return c.createdAt }
func (c *Character) UpdatedAt() time.Time  { return c.updatedAt }

// ========== 业务行为（充血模型核心）==========

// UpdateProfile 更新角色信息（业务规则验证）
// 只修改内存状态，不调用数据库
func (c *Character) UpdateProfile(name, description, systemPrompt string) error {
	// 业务规则：名称不能为空
	if name == "" {
		return ErrCharacterNameRequired
	}

	// 更新状态
	c.name = name
	c.description = description
	c.systemPrompt = systemPrompt
	c.updatedAt = time.Now()

	return nil
}

// UpdateLanguage 更新角色语言
func (c *Character) UpdateLanguage(language string) error {
	// 业务规则：只支持 zh 和 en
	if language != "zh" && language != "en" {
		return ErrInvalidLanguage
	}

	c.language = language
	c.updatedAt = time.Now()
	return nil
}

// UpdateScene 更新场景配置
func (c *Character) UpdateScene(scene []string) {
	if scene == nil {
		c.scene = nil
	} else {
		c.scene = make([]string, len(scene))
		copy(c.scene, scene)
	}
	c.updatedAt = time.Now()
}

// UpdateAIConfig 更新 AI 配置
func (c *Character) UpdateAIConfig(aiConfig *AIConfig) error {
	if aiConfig == nil {
		return ErrInvalidAIConfig
	}

	c.aiConfig = aiConfig
	c.updatedAt = time.Now()
	return nil
}

// SoftDelete 软删除（标记删除时间）
// 只修改内存状态，不调用数据库
func (c *Character) SoftDelete() error {
	// 业务规则：不能重复删除
	if c.IsDeleted() {
		return ErrCharacterAlreadyDeleted
	}

	now := time.Now()
	c.deletedAt = &now
	c.updatedAt = now
	return nil
}

// Restore 恢复已删除的角色
func (c *Character) Restore() error {
	// 业务规则：只能恢复已删除的角色
	if !c.IsDeleted() {
		return ErrCharacterNotDeleted
	}

	c.deletedAt = nil
	c.updatedAt = time.Now()
	return nil
}

// IsDeleted 判断是否已删除
func (c *Character) IsDeleted() bool {
	return c.deletedAt != nil
}

// IsOwnedBy 判断是否由指定用户创建（权限校验）
func (c *Character) IsOwnedBy(userID uuid.UUID) bool {
	return c.createdBy == userID
}

// ========== 领域不变式（业务约束验证）==========

// Validate 验证领域对象完整性
func (c *Character) Validate() error {
	// 业务规则 1：名称不能为空
	if c.name == "" {
		return ErrCharacterNameRequired
	}

	// 业务规则 2：必须关联创建者
	if c.createdBy == uuid.Nil {
		return ErrCharacterCreatorRequired
	}

	// 业务规则 3：语言只能是 zh 或 en
	if c.language != "zh" && c.language != "en" {
		return ErrInvalidLanguage
	}

	// 业务规则 4：AI 配置不能为空
	if c.aiConfig == nil {
		return ErrInvalidAIConfig
	}

	return nil
}
