package character

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	demov1 "demo/api/generated/demo/v1"
	"demo/ent"
	"demo/internal/grpc/services/auth"
	"demo/internal/models/characters"
	memorymodel "demo/internal/models/memory"

	"github.com/google/uuid"
)

// CharacterService 角色服务
type CharacterService struct {
	demov1.UnimplementedCharacterServiceServer

	characterModel *characters.CharacterModel
	memoryModel    *memorymodel.MemoryModel
	logger         *slog.Logger
}

// NewCharacterService 创建角色服务
func NewCharacterService(
	characterModel *characters.CharacterModel,
	memoryModel *memorymodel.MemoryModel,
	logger *slog.Logger,
) *CharacterService {
	return &CharacterService{
		characterModel: characterModel,
		memoryModel:    memoryModel,
		logger:         logger,
	}
}

// CreateCharacter 创建角色
func (s *CharacterService) CreateCharacter(ctx context.Context, req *demov1.CreateCharacterRequest) (*demov1.CreateCharacterResponse, error) {
	// 获取当前用户 ID
	userID, err := auth.GetUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("unauthorized: %w", err)
	}

	// 解析 JSON 字段
	brain := parseJSONField(req.GetBrain())
	voice := parseJSONField(req.GetVoice())
	ear := parseJSONField(req.GetEar())
	eye := parseJSONField(req.GetEye())

	// 创建角色
	character, err := s.characterModel.Create(ctx, characters.CreateParams{
		Name:         req.GetName(),
		Description:  req.GetDescription(),
		SystemPrompt: req.GetSystemPrompt(),
		Language:     req.GetLanguage(),
		Scene:        req.GetScene(),
		Brain:        brain,
		Voice:        voice,
		Ear:          ear,
		Eye:          eye,
		CreatedBy:    userID,
	})
	if err != nil {
		s.logger.ErrorContext(ctx, "Failed to create character",
			slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to create character: %w", err)
	}

	s.logger.InfoContext(ctx, "Character created",
		slog.String("character_id", character.ID.String()),
		slog.String("name", character.Name))

	return &demov1.CreateCharacterResponse{
		Character: entityToProto(character),
	}, nil
}

// GetCharacter 获取角色详情（包含记忆）
func (s *CharacterService) GetCharacter(ctx context.Context, req *demov1.GetCharacterRequest) (*demov1.GetCharacterResponse, error) {
	// 获取当前用户 ID
	userID, err := auth.GetUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("unauthorized: %w", err)
	}

	// 解析角色 ID
	characterID, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid character id: %w", err)
	}

	// 获取角色（验证所有权）
	character, err := s.characterModel.Get(ctx, characters.GetFilters{
		ID:        characterID,
		CreatedBy: userID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get character: %w", err)
	}
	if character == nil {
		return nil, fmt.Errorf("character not found")
	}

	// 获取该角色关联的所有记忆（按用户区分）
	memoryBanks, err := s.memoryModel.ListByCharacter(ctx, characterID)
	if err != nil {
		s.logger.WarnContext(ctx, "Failed to get memory banks",
			slog.String("character_id", characterID.String()),
			slog.String("error", err.Error()))
		// 不返回错误，允许继续返回角色信息
	}

	return &demov1.GetCharacterResponse{
		Detail: &demov1.CharacterDetail{
			Character:   entityToProto(character),
			MemoryBanks: memoryBanksToProto(memoryBanks),
		},
	}, nil
}

// ListCharacters 列表角色（只返回当前用户创建的）
func (s *CharacterService) ListCharacters(ctx context.Context, req *demov1.ListCharactersRequest) (*demov1.ListCharactersResponse, error) {
	// 获取当前用户 ID
	userID, err := auth.GetUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("unauthorized: %w", err)
	}

	// 分页参数
	pageSize := int(req.GetPagination().GetPageSize())
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	offset := 0
	if req.GetPagination().GetPageToken() != "" {
		// 简单的偏移分页
		fmt.Sscanf(req.GetPagination().GetPageToken(), "%d", &offset)
	}

	// 查询角色列表
	charactersList, err := s.characterModel.List(ctx, characters.ListFilters{
		CreatedBy: userID,
		Name:      req.GetName(),
		Limit:     pageSize,
		Offset:    offset,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list characters: %w", err)
	}

	// 获取总数
	total, err := s.characterModel.Count(ctx, characters.ListFilters{
		CreatedBy: userID,
		Name:      req.GetName(),
	})
	if err != nil {
		s.logger.WarnContext(ctx, "Failed to count characters",
			slog.String("error", err.Error()))
	}

	// 计算下一页 token
	nextPageToken := ""
	if len(charactersList) == pageSize {
		nextPageToken = fmt.Sprintf("%d", offset+pageSize)
	}

	return &demov1.ListCharactersResponse{
		Characters: entitiesToProto(charactersList),
		Pagination: &demov1.PaginationResponse{
			NextPageToken: nextPageToken,
			TotalCount:    int32(total),
		},
	}, nil
}

// UpdateCharacter 更新角色
func (s *CharacterService) UpdateCharacter(ctx context.Context, req *demov1.UpdateCharacterRequest) (*demov1.UpdateCharacterResponse, error) {
	// 获取当前用户 ID
	userID, err := auth.GetUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("unauthorized: %w", err)
	}

	// 解析角色 ID
	characterID, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid character id: %w", err)
	}

	// 验证所有权
	existing, err := s.characterModel.Get(ctx, characters.GetFilters{
		ID:        characterID,
		CreatedBy: userID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get character: %w", err)
	}
	if existing == nil {
		return nil, fmt.Errorf("character not found or not owned by you")
	}

	// 构建更新参数
	params := characters.UpdateParams{
		ID: characterID,
	}

	if req.Name != nil {
		params.Name = req.Name
	}
	if req.Description != nil {
		params.Description = req.Description
	}
	if req.SystemPrompt != nil {
		params.SystemPrompt = req.SystemPrompt
	}
	if req.Language != nil {
		params.Language = req.Language
	}
	if len(req.Scene) > 0 {
		params.Scene = req.Scene
	}
	if req.Brain != nil {
		brain := parseJSONField(*req.Brain)
		params.Brain = &brain
	}
	if req.Voice != nil {
		voice := parseJSONField(*req.Voice)
		params.Voice = &voice
	}
	if req.Ear != nil {
		ear := parseJSONField(*req.Ear)
		params.Ear = &ear
	}
	if req.Eye != nil {
		eye := parseJSONField(*req.Eye)
		params.Eye = &eye
	}

	// 更新角色
	character, err := s.characterModel.Update(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("failed to update character: %w", err)
	}

	s.logger.InfoContext(ctx, "Character updated",
		slog.String("character_id", character.ID.String()))

	return &demov1.UpdateCharacterResponse{
		Character: entityToProto(character),
	}, nil
}

// DeleteCharacter 删除角色
func (s *CharacterService) DeleteCharacter(ctx context.Context, req *demov1.DeleteCharacterRequest) (*demov1.DeleteCharacterResponse, error) {
	// 获取当前用户 ID
	userID, err := auth.GetUserIDFromContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("unauthorized: %w", err)
	}

	// 解析角色 ID
	characterID, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid character id: %w", err)
	}

	// 验证所有权
	existing, err := s.characterModel.Get(ctx, characters.GetFilters{
		ID:        characterID,
		CreatedBy: userID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get character: %w", err)
	}
	if existing == nil {
		return nil, fmt.Errorf("character not found or not owned by you")
	}

	// 软删除角色
	err = s.characterModel.Delete(ctx, characterID)
	if err != nil {
		return nil, fmt.Errorf("failed to delete character: %w", err)
	}

	s.logger.InfoContext(ctx, "Character deleted",
		slog.String("character_id", characterID.String()))

	return &demov1.DeleteCharacterResponse{}, nil
}

// ========================================
// Helper functions
// ========================================

func parseJSONField(jsonStr string) map[string]any {
	if jsonStr == "" {
		return map[string]any{}
	}
	var result map[string]any
	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		return map[string]any{}
	}
	return result
}

func toJSONString(m map[string]any) string {
	if m == nil {
		return "{}"
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func entityToProto(c *ent.Character) *demov1.Character {
	if c == nil {
		return nil
	}
	return &demov1.Character{
		Id:           c.ID.String(),
		Name:         c.Name,
		Description:  c.Description,
		SystemPrompt: c.SystemPrompt,
		Language:     string(c.Language),
		Scene:        c.Scene,
		Brain:        toJSONString(c.Brain),
		Voice:        toJSONString(c.Voice),
		Ear:          toJSONString(c.Ear),
		Eye:          toJSONString(c.Eye),
		CreatedBy:    c.CreatedBy.String(),
		CreatedAt:    c.CreatedAt.Unix(),
		UpdatedAt:    c.UpdatedAt.Unix(),
	}
}

func entitiesToProto(chars []*ent.Character) []*demov1.Character {
	result := make([]*demov1.Character, len(chars))
	for i, c := range chars {
		result[i] = entityToProto(c)
	}
	return result
}

func memoryBanksToProto(banks []*ent.MemoryBank) []*demov1.MemoryBank {
	if banks == nil {
		return nil
	}
	result := make([]*demov1.MemoryBank, len(banks))
	for i, b := range banks {
		pb := &demov1.MemoryBank{
			Id:               b.ID.String(),
			SummaryMemories:  b.SummaryMemories,
			SummaryLastRound: b.SummaryLastRound,
			CreatedAt:        b.CreatedAt.Unix(),
			UpdatedAt:        b.UpdatedAt.Unix(),
		}
		// 从预加载的边获取关联 ID
		if b.Edges.Character != nil {
			pb.CharacterId = b.Edges.Character.ID.String()
		}
		if b.Edges.User != nil {
			pb.UserId = b.Edges.User.ID.String()
		}
		result[i] = pb
	}
	return result
}
