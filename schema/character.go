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
		// 主键
		field.UUID("id", uuid.UUID{}).
			Default(uuid.New).
			Unique().
			Immutable().
			Comment("角色唯一标识"),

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
			Comment(`LLM 配置，格式：{
				"provider": "doubao",
				"model": "",
				"api_url": "",
				"api_key": "sk-xxx",
				"temperature": 0.7,
				"max_tokens": 1000
			}`),

		field.JSON("voice", map[string]any{}).
			Default(map[string]any{}).
			Comment(`TTS 配置，格式：{
				"provider": "doubao",
				"speaker_id": "S_xxx",
				"api_url": "wss://openspeech.bytedance.com",
				"api_key": "xxx",
				"speech_rate": 0,
				"pitch_rate": 0
			}`),

		field.JSON("ear", map[string]any{}).
			Default(map[string]any{}).
			Comment(`ASR 配置，格式：{
				"provider": "qwen",
				"model": "whisper-1",
				"api_url": "",
				"api_key": "sk-xxx",
				"language": "zh"
			}`),

		field.JSON("eye", map[string]any{}).
			Optional().
			Comment(`VLM 配置（异步视觉理解），格式：{
				"enabled": true,
				"provider": "qwen",
				"model": "",
				"api_url": "",
				"api_key": "sk-xxx",
				"prompt": ""
			}`),

		// 时间戳（Ent 自动管理）
		field.Time("created_at").
			Immutable().
			Comment("创建时间"),

		field.Time("updated_at").
			Comment("更新时间"),

		// 软删除
		field.Time("deleted_at").
			Optional().
			Nillable().
			Comment("删除时间（软删除）"),
	}
}

// Edges of the Character.
func (Character) Edges() []ent.Edge {
	return []ent.Edge{
		// Character has many MemoryBanks
		edge.To("memory_banks", MemoryBank.Type).
			Comment("角色的记忆库"),
	}
}
