package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

type MemoryBank struct {
	ent.Schema
}

func (MemoryBank) Fields() []ent.Field {
	return []ent.Field{
		field.String("summary_memories").Default(""),
		field.String("summary_last_round").Default(""),
	}
}

func (MemoryBank) Mixin() []ent.Mixin {
	return []ent.Mixin{
		IDMixin{},
		TimeMixin{},
	}
}

func (MemoryBank) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("character", Character.Type).
			Ref("memory_banks").
			Unique().
			Required(),
		edge.From("user", User.Type).
			Ref("memory_banks").
			Unique().
			Required(),
	}
}

func (MemoryBank) Indexes() []ent.Index {
	return []ent.Index{
		index.Edges("character", "user").Unique(),
	}
}
