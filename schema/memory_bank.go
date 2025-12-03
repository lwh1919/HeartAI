package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"github.com/google/uuid"
)

// MemoryBank holds the schema definition for the MemoryBank entity.
type MemoryBank struct {
	ent.Schema
}

// Fields of the MemoryBank.
func (MemoryBank) Fields() []ent.Field {
	return []ent.Field{
		// 主键
		field.UUID("id", uuid.UUID{}).
			Default(uuid.New).
			Unique().
			Immutable().
			Comment("记忆库唯一标识"),

		// 外键
		field.UUID("character_id", uuid.UUID{}).
			Comment("关联的角色ID"),

		field.UUID("user_id", uuid.UUID{}).
			Comment("关联的用户ID"),

		// 记忆内容
		field.Text("summary_memories").
			Default("").
			Comment("历史记忆摘要"),

		field.Text("summary_last_round").
			Default("").
			Comment("上一轮对话摘要，仅用于招呼语"),

		// 时间戳（Ent 自动管理）
		field.Time("created_at").
			Immutable().
			Comment("创建时间"),

		field.Time("updated_at").
			Comment("更新时间"),
	}
}

// Edges of the MemoryBank.
func (MemoryBank) Edges() []ent.Edge {
	return []ent.Edge{
		// MemoryBank belongs to Character
		edge.From("character", Character.Type).
			Ref("memory_banks").
			Field("character_id").
			Unique().
			Required().
			Comment("所属角色"),

		// MemoryBank belongs to User
		edge.From("user", User.Type).
			Ref("memory_banks").
			Field("user_id").
			Unique().
			Required().
			Comment("所属用户"),
	}
}
