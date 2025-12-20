package schema

import (
	"entgo.io/ent"
	"entgo.io/ent/schema/field"
)

// ConfigKV 配置键值对存储
// 用于存储系统配置，如提示词模板、Provider 配置等
type ConfigKV struct {
	ent.Schema
}

func (ConfigKV) Fields() []ent.Field {
	return []ent.Field{
		field.String("key").NotEmpty().Unique().Comment("配置键，如 prompt.greeting"),
		field.String("value").Default("").Comment("配置值，如提示词内容"),
		field.String("description").Default("").Comment("配置描述"),
	}
}

func (ConfigKV) Mixin() []ent.Mixin {
	return []ent.Mixin{
		IDMixin{},
		TimeMixin{},
		SoftDeleteMixin{},
	}
}

