package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"

	"github.com/google/uuid"
)

// Character holds the schema definition for the Character entity.
type Character struct {
	ent.Schema
}

// Fields of the Character.
func (Character) Fields() []ent.Field {
	return []ent.Field{
		// 基础信息
		field.String("name").
			NotEmpty().
			Comment("角色名称"),

		field.String("description").
			Default("").
			Comment("角色简介"),

		// 人格核心
		field.Text("system_prompt").
			Default("").
			Comment("人设核心提示词"),

		field.Enum("language").
			Values("zh", "en").
			Default("zh").
			Comment("角色语言"),

		field.JSON("scene", []string{}).
			Optional().
			Comment("场景数组，JSON格式"),

		// 组件配置（JSON格式）
		field.JSON("brain", map[string]any{}).
			Default(map[string]any{}).
			Comment(`LLM 配置`),

		field.JSON("voice", map[string]any{}).
			Default(map[string]any{}).
			Comment(`TTS 配置`),

		field.JSON("ear", map[string]any{}).
			Default(map[string]any{}).
			Comment(`ASR 配置`),

		field.JSON("eye", map[string]any{}).
			Optional().
			Comment(`VLM 配置`),

		// 创建者
		field.UUID("created_by", uuid.UUID{}).
			Comment("创建者 ID"),

		// 软删除
		field.Time("deleted_at").
			Optional().
			Nillable().
			Comment("删除时间（软删除）"),
	}
}

// Mixin of the Character.
func (Character) Mixin() []ent.Mixin {
	return []ent.Mixin{
		IDMixin{},
		TimeMixin{},
	}
}

// Edges of the Character.
func (Character) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("memory_banks", MemoryBank.Type).StorageKey(edge.Column("character")),
		// 创建者关系
		edge.From("creator", User.Type).
			Ref("characters").
			Field("created_by").
			Unique().
			Required(),
	}
}
