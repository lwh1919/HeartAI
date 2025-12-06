package server

import (
	"context"
	"time"

	"demo/ent"

	"github.com/google/uuid"
)

// 前端测试默认角色 ID
const TestCharacterID = "a1b2c3d4-e5f6-4789-a1b2-c3d4e5f67890"

// CreateTestCharacter 创建固定 ID 的测试角色（用于前端测试）
// 如果角色已存在，则更新其配置
func CreateTestCharacter(ctx context.Context, db *ent.Client) (*ent.Character, error) {
	characterID := uuid.MustParse(TestCharacterID)
	now := time.Now()

	// 尝试查找现有角色
	existing, _ := db.Character.Get(ctx, characterID)
	if existing != nil {
		// 更新现有角色
		return db.Character.UpdateOne(existing).
			SetName("前端测试角色").
			SetDescription("用于前端开发和集成测试的默认 AI 助手").
			SetSystemPrompt("你是一个友好的 AI 助手，可以看到用户的图片。请用简短、自然的中文回答，展现你的个性。").
			SetLanguage("zh").
			SetScene([]string{"办公室", "日常对话"}).
			SetBrain(map[string]any{
				"provider":    "deepseek",
				"model":       "deepseek-chat",
				"temperature": 0.7,
				"max_tokens":  2000,
			}).
			SetVoice(map[string]any{
				"provider":   "doubao",
				"speaker_id": "doubao_male_1",
			}).
			SetEar(map[string]any{
				"provider":   "qwen",
				"model":      "qwen3-asr-flash",
				"enable_itn": true,
			}).
			SetEye(map[string]any{
				"enabled":  true,
				"provider": "qwen",
				"model":    "qwen3-vl-plus",
				"prompt":   "用一句话描述用户表情、形象/穿着、肢体语言和周遭环境",
			}).
			SetUpdatedAt(now).
			ClearDeletedAt().
			Save(ctx)
	}

	// 创建新角色（指定固定 ID）
	return db.Character.Create().
		SetID(characterID).
		SetName("前端测试角色").
		SetDescription("用于前端开发和集成测试的默认 AI 助手").
		SetSystemPrompt("你是一个友好的 AI 助手，可以看到用户的图片。请用简短、自然的中文回答，展现你的个性。").
		SetLanguage("zh").
		SetScene([]string{"办公室", "日常对话"}).
		SetBrain(map[string]any{
			"provider":    "deepseek",
			"model":       "deepseek-chat",
			"temperature": 0.7,
			"max_tokens":  2000,
		}).
		SetVoice(map[string]any{
			"provider":   "doubao",
			"speaker_id": "doubao_male_1",
		}).
		SetEar(map[string]any{
			"provider":   "qwen",
			"model":      "qwen3-asr-flash",
			"enable_itn": true,
		}).
		SetEye(map[string]any{
			"enabled":  true,
			"provider": "qwen",
			"model":    "qwen3-vl-plus",
			"prompt":   "用一句话描述用户表情、形象/穿着、肢体语言和周遭环境",
		}).
		SetCreatedAt(now).
		SetUpdatedAt(now).
		Save(ctx)
}
