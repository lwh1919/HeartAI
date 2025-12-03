package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"github.com/google/uuid"
)

// User holds the schema definition for the User entity.
type User struct {
	ent.Schema
}

// Fields of the User.
func (User) Fields() []ent.Field {
	return []ent.Field{
		// 主键
		field.UUID("id", uuid.UUID{}).
			Default(uuid.New).
			Unique().
			Immutable().
			Comment("用户唯一标识"),

		// 基础信息
		field.String("name").
			NotEmpty().
			Comment("用户名称"),

		// 时间戳（Ent 自动管理）
		field.Time("created_at").
			Immutable().
			Comment("创建时间"),

		field.Time("updated_at").
			Comment("更新时间"),
	}
}

// Edges of the User.
func (User) Edges() []ent.Edge {
	return []ent.Edge{
		// User has many MemoryBanks
		edge.To("memory_banks", MemoryBank.Type).
			Comment("用户的记忆库"),
	}
}
