package services

import (
	"context"
	"log/slog"
	"time"

	"demo/ent"
	"demo/ent/character"
	asrmock "demo/internal/pipeline/asr/mock"
	"demo/internal/pipeline/interfaces"
	llmmock "demo/internal/pipeline/llm/mock"
	ttsmock "demo/internal/pipeline/tts/mock"
	vlmmock "demo/internal/pipeline/vlm/mock"
	"demo/pkg/errors"

	"github.com/google/uuid"
)

// CharacterService 角色管理服务
type CharacterService struct {
	db     *ent.Client
	logger *slog.Logger
}

// NewCharacterService 创建角色服务
func NewCharacterService(db *ent.Client, logger *slog.Logger) *CharacterService {
	return &CharacterService{
		db:     db,
		logger: logger,
	}
}

// CreateCharacterRequest 创建角色请求
type CreateCharacterRequest struct {
	Name         string             `json:"name"`
	Description  string             `json:"description"`
	SystemPrompt string             `json:"system_prompt"`
	Language     character.Language `json:"language"`
	Scene        []string           `json:"scene"`
	Brain        map[string]any     `json:"brain"`
	Voice        map[string]any     `json:"voice"`
	Ear          map[string]any     `json:"ear"`
	Eye          map[string]any     `json:"eye"`
}

// UpdateCharacterRequest 更新角色请求
type UpdateCharacterRequest struct {
	Name         *string             `json:"name,omitempty"`
	Description  *string             `json:"description,omitempty"`
	SystemPrompt *string             `json:"system_prompt,omitempty"`
	Language     *character.Language `json:"language,omitempty"`
	Scene        []string            `json:"scene,omitempty"`
	Brain        map[string]any      `json:"brain,omitempty"`
	Voice        map[string]any      `json:"voice,omitempty"`
	Ear          map[string]any      `json:"ear,omitempty"`
	Eye          map[string]any      `json:"eye,omitempty"`
}

// Create 创建角色
func (s *CharacterService) Create(ctx context.Context, req *CreateCharacterRequest) (*ent.Character, error) {
	// TODO: 实现创建逻辑
	s.logger.Info("Creating character", slog.String("name", req.Name))

	char, err := s.db.Character.
		Create().
		SetName(req.Name).
		SetDescription(req.Description).
		SetSystemPrompt(req.SystemPrompt).
		SetLanguage(req.Language).
		SetScene(req.Scene).
		SetBrain(req.Brain).
		SetVoice(req.Voice).
		SetEar(req.Ear).
		SetEye(req.Eye).
		Save(ctx)

	if err != nil {
		return nil, errors.Wrap(err, "CREATE_CHARACTER_FAILED", "Failed to create character")
	}

	s.logger.Info("Character created", slog.String("id", char.ID.String()))
	return char, nil
}

// Get 获取角色
func (s *CharacterService) Get(ctx context.Context, id uuid.UUID) (*ent.Character, error) {
	// TODO: 实现获取逻辑（过滤软删除）
	s.logger.Info("Getting character", slog.String("id", id.String()))

	char, err := s.db.Character.
		Query().
		Where(
			character.ID(id),
			character.DeletedAtIsNil(), // 过滤软删除
		).
		Only(ctx)

	if err != nil {
		if ent.IsNotFound(err) {
			return nil, errors.ErrCharacterNotFound
		}
		return nil, errors.Wrap(err, "GET_CHARACTER_FAILED", "Failed to get character")
	}

	return char, nil
}

// Update 更新角色
func (s *CharacterService) Update(ctx context.Context, id uuid.UUID, req *UpdateCharacterRequest) (*ent.Character, error) {
	// TODO: 实现更新逻辑
	s.logger.Info("Updating character", slog.String("id", id.String()))

	// 构建更新查询
	update := s.db.Character.
		UpdateOneID(id)

	if req.Name != nil {
		update = update.SetName(*req.Name)
	}
	if req.Description != nil {
		update = update.SetDescription(*req.Description)
	}
	if req.SystemPrompt != nil {
		update = update.SetSystemPrompt(*req.SystemPrompt)
	}
	if req.Language != nil {
		update = update.SetLanguage(*req.Language)
	}
	if req.Scene != nil {
		update = update.SetScene(req.Scene)
	}
	if req.Brain != nil {
		update = update.SetBrain(req.Brain)
	}
	if req.Voice != nil {
		update = update.SetVoice(req.Voice)
	}
	if req.Ear != nil {
		update = update.SetEar(req.Ear)
	}
	if req.Eye != nil {
		update = update.SetEye(req.Eye)
	}

	char, err := update.Save(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, errors.ErrCharacterNotFound
		}
		return nil, errors.Wrap(err, "UPDATE_CHARACTER_FAILED", "Failed to update character")
	}

	s.logger.Info("Character updated", slog.String("id", id.String()))
	return char, nil
}

// Delete 软删除角色
func (s *CharacterService) Delete(ctx context.Context, id uuid.UUID) error {
	// TODO: 实现软删除逻辑
	s.logger.Info("Deleting character", slog.String("id", id.String()))

	// Ent 需要手动实现软删除
	_, err := s.db.Character.
		UpdateOneID(id).
		SetDeletedAt(time.Now()).
		Save(ctx)

	if err != nil {
		if ent.IsNotFound(err) {
			return errors.ErrCharacterNotFound
		}
		return errors.Wrap(err, "DELETE_CHARACTER_FAILED", "Failed to delete character")
	}

	s.logger.Info("Character deleted", slog.String("id", id.String()))
	return nil
}

// LoadProviders 根据角色配置加载 Provider 实例
func (s *CharacterService) LoadProviders(ctx context.Context, char *ent.Character) (*Providers, error) {
	// TODO: 根据 JSON 配置创建真实的 Providers
	// 当前返回 Mock Providers

	s.logger.Info("Loading providers for character",
		slog.String("character_id", char.ID.String()),
		slog.String("character_name", char.Name),
	)

	// 解析配置
	brainConfig := char.Brain
	voiceConfig := char.Voice
	earConfig := char.Ear
	eyeConfig := char.Eye

	s.logger.Debug("Provider configs",
		slog.Any("brain", brainConfig),
		slog.Any("voice", voiceConfig),
		slog.Any("ear", earConfig),
		slog.Any("eye", eyeConfig),
	)

	// TODO: 根据配置创建真实的 Providers
	// 例如：
	// - brain.provider == "doubao" -> 创建豆包 LLM Provider
	// - voice.provider == "doubao" -> 创建豆包 TTS Provider
	// - ear.provider == "qwen" -> 创建通义 ASR Provider
	// - eye.provider == "qwen" -> 创建通义 VLM Provider

	return &Providers{
		ASR: asrmock.NewMockASRClient(),
		LLM: llmmock.NewMockLLMClient(s.logger),
		TTS: ttsmock.NewMockTTSClient(),
		VLM: vlmmock.NewMockVLMClient(),
	}, nil
}

// Providers Provider 集合
type Providers struct {
	ASR interfaces.ASRClient
	LLM interfaces.LLMClient
	TTS interfaces.TTSClient
	VLM interfaces.VLMClient
}
