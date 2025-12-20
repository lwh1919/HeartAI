package character

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	demov1 "demo/api/generated/demo/v1"
	domainchar "demo/internal/biz/domain/character"
	"demo/internal/biz/domain/memory"
	"demo/internal/biz/repo"
	"demo/internal/biz/usecase"
	grpccontext "demo/internal/interface/grpc/context"

	"github.com/google/uuid"
)

// CharacterService 角色服务（协议适配层）
// 职责：
// 1. gRPC 请求/响应转换（Proto ↔ Domain）
// 2. 调用 Usecase 处理业务逻辑
// 3. 错误处理和日志记录
// 原则：薄的适配层，不包含业务逻辑
type CharacterService struct {
	demov1.UnimplementedCharacterServiceServer

	characterUsecase *usecase.CharacterUsecase
	logger           *slog.Logger
}

// NewCharacterService 创建角色服务
func NewCharacterService(
	characterUsecase *usecase.CharacterUsecase,
	logger *slog.Logger,
) *CharacterService {
	return &CharacterService{
		characterUsecase: characterUsecase,
		logger:           logger,
	}
}

// CreateCharacter 创建角色
func (s *CharacterService) CreateCharacter(ctx context.Context, req *demov1.CreateCharacterRequest) (*demov1.CreateCharacterResponse, error) {
	// 获取当前用户 ID
	userID, err := grpccontext.GetUserIDOrError(ctx)
	if err != nil {
		return nil, fmt.Errorf("unauthorized: %w", err)
	}

	// 解析 JSON 字段
	brain := parseJSONField(req.GetBrain())
	voice := parseJSONField(req.GetVoice())
	ear := parseJSONField(req.GetEar())
	eye := parseJSONField(req.GetEye())

	// 构建 AIConfig 值对象
	aiConfig := domainchar.NewAIConfig(brain, voice, ear, eye)

	// 调用 Usecase（业务逻辑在 Usecase 和 Domain 层）
	char, err := s.characterUsecase.CreateCharacter(ctx, usecase.CreateCharacterParams{
		Name:         req.GetName(),
		Description:  req.GetDescription(),
		SystemPrompt: req.GetSystemPrompt(),
		Language:     req.GetLanguage(),
		Scene:        req.GetScene(),
		AIConfig:     aiConfig,
		CreatedBy:    userID,
	})
	if err != nil {
		s.logger.ErrorContext(ctx, "Failed to create character",
			slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to create character: %w", err)
	}

	s.logger.InfoContext(ctx, "Character created",
		slog.String("character_id", char.ID().String()),
		slog.String("name", char.Name()))

	return &demov1.CreateCharacterResponse{
		Character: domainToProto(char),
	}, nil
}

// GetCharacter 获取角色详情（包含记忆）
func (s *CharacterService) GetCharacter(ctx context.Context, req *demov1.GetCharacterRequest) (*demov1.GetCharacterResponse, error) {
	// 1. 协议转换：解析参数
	userID, err := grpccontext.GetUserIDOrError(ctx)
	if err != nil {
		return nil, fmt.Errorf("unauthorized: %w", err)
	}

	characterID, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid character id: %w", err)
	}

	// 2. 调用单个 Usecase（应用层内部完成编排）
	detail, err := s.characterUsecase.GetCharacterDetail(ctx, characterID, userID, true)
	if err != nil {
		s.logger.ErrorContext(ctx, "Failed to get character",
			slog.String("character_id", characterID.String()),
			slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to get character: %w", err)
	}

	// 3. 协议转换：Domain → Proto（只做转换，不做编排）
	return &demov1.GetCharacterResponse{
		Detail: &demov1.CharacterDetail{
			Character:   domainToProto(detail.Character),
			MemoryBanks: memoriesToProto(detail.MemoryBanks),
		},
	}, nil
}

// ListCharacters 列出角色列表
func (s *CharacterService) ListCharacters(ctx context.Context, req *demov1.ListCharactersRequest) (*demov1.ListCharactersResponse, error) {
	// 获取当前用户 ID
	userID, err := grpccontext.GetUserIDOrError(ctx)
	if err != nil {
		return nil, fmt.Errorf("unauthorized: %w", err)
	}

	// 构建过滤器
	page := 1
	pageSize := 20 // 默认分页大小

	if req.Pagination != nil {
		if req.Pagination.PageSize > 0 {
			pageSize = int(req.Pagination.PageSize)
		}
		// TODO: 支持 page_token
	}

	filters := repo.CharacterListFilters{
		Name:      req.GetName(),
		CreatedBy: userID,
		Page:      page,
		PageSize:  pageSize,
	}

	if filters.PageSize == 0 {
		filters.PageSize = 20
	}
	if filters.Page == 0 {
		filters.Page = 1
	}

	// 调用 Usecase
	characters, total, err := s.characterUsecase.ListCharacters(ctx, filters)
	if err != nil {
		s.logger.ErrorContext(ctx, "Failed to list characters",
			slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to list characters: %w", err)
	}

	// 转换为 Proto
	protoChars := make([]*demov1.Character, len(characters))
	for i, char := range characters {
		protoChars[i] = domainToProto(char)
	}

	// 计算下一页 token
	var nextPageToken string
	if len(characters) == filters.PageSize {
		nextPageToken = fmt.Sprintf("%d", filters.Page+1)
	}

	return &demov1.ListCharactersResponse{
		Characters: protoChars,
		Pagination: &demov1.PaginationResponse{
			NextPageToken: nextPageToken,
			TotalCount:    int32(total),
		},
	}, nil
}

// UpdateCharacter 更新角色
func (s *CharacterService) UpdateCharacter(ctx context.Context, req *demov1.UpdateCharacterRequest) (*demov1.UpdateCharacterResponse, error) {
	// 获取当前用户 ID
	userID, err := grpccontext.GetUserIDOrError(ctx)
	if err != nil {
		return nil, fmt.Errorf("unauthorized: %w", err)
	}

	// 解析角色 ID
	characterID, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid character id: %w", err)
	}

	// 解析 JSON 字段
	brain := parseJSONField(req.GetBrain())
	voice := parseJSONField(req.GetVoice())
	ear := parseJSONField(req.GetEar())
	eye := parseJSONField(req.GetEye())

	// 构建 AIConfig 值对象
	aiConfig := domainchar.NewAIConfig(brain, voice, ear, eye)

	// 调用 Usecase
	char, err := s.characterUsecase.UpdateCharacter(ctx, characterID, userID, usecase.UpdateCharacterParams{
		Name:         req.GetName(),
		Description:  req.GetDescription(),
		SystemPrompt: req.GetSystemPrompt(),
		Language:     req.GetLanguage(),
		Scene:        req.GetScene(),
		AIConfig:     aiConfig,
	})
	if err != nil {
		s.logger.ErrorContext(ctx, "Failed to update character",
			slog.String("character_id", characterID.String()),
			slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to update character: %w", err)
	}

	s.logger.InfoContext(ctx, "Character updated",
		slog.String("character_id", char.ID().String()),
		slog.String("name", char.Name()))

	return &demov1.UpdateCharacterResponse{
		Character: domainToProto(char),
	}, nil
}

// DeleteCharacter 删除角色（软删除）
func (s *CharacterService) DeleteCharacter(ctx context.Context, req *demov1.DeleteCharacterRequest) (*demov1.DeleteCharacterResponse, error) {
	// 获取当前用户 ID
	userID, err := grpccontext.GetUserIDOrError(ctx)
	if err != nil {
		return nil, fmt.Errorf("unauthorized: %w", err)
	}

	// 解析角色 ID
	characterID, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid character id: %w", err)
	}

	// 调用 Usecase
	err = s.characterUsecase.DeleteCharacter(ctx, characterID, userID)
	if err != nil {
		s.logger.ErrorContext(ctx, "Failed to delete character",
			slog.String("character_id", characterID.String()),
			slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to delete character: %w", err)
	}

	s.logger.InfoContext(ctx, "Character deleted",
		slog.String("character_id", characterID.String()))

	return &demov1.DeleteCharacterResponse{}, nil
}

// ========== 辅助方法 ==========

// domainToProto 领域对象转 Proto（适配层职责）
func domainToProto(char *domainchar.Character) *demov1.Character {
	return &demov1.Character{
		Id:           char.ID().String(),
		Name:         char.Name(),
		Description:  char.Description(),
		SystemPrompt: char.SystemPrompt(),
		Language:     char.Language(),
		Scene:        char.Scene(),
		Brain:        serializeJSONField(char.AIConfig().Brain),
		Voice:        serializeJSONField(char.AIConfig().Voice),
		Ear:          serializeJSONField(char.AIConfig().Ear),
		Eye:          serializeJSONField(char.AIConfig().Eye),
		CreatedBy:    char.CreatedBy().String(),
		CreatedAt:    char.CreatedAt().Unix(),
		UpdatedAt:    char.UpdatedAt().Unix(),
	}
}

// parseJSONField 解析 JSON 字段（如果为空，返回空 map）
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

// serializeJSONField 序列化 JSON 字段
func serializeJSONField(data map[string]any) string {
	if len(data) == 0 {
		return "{}"
	}

	bytes, err := json.Marshal(data)
	if err != nil {
		return "{}"
	}

	return string(bytes)
}

// memoriesToProto 记忆列表转 Proto（协议转换）
func memoriesToProto(memories []*memory.Memory) []*demov1.MemoryBank {
	if len(memories) == 0 {
		return nil
	}

	memoryBanks := make([]*demov1.MemoryBank, len(memories))
	for i, mem := range memories {
		memoryBanks[i] = &demov1.MemoryBank{
			Id:               mem.ID().String(),
			CharacterId:      mem.CharacterID().String(),
			UserId:           mem.UserID().String(),
			SummaryMemories:  mem.LongTermMemory(),
			SummaryLastRound: mem.LastRoundMemory(),
			UpdatedAt:        mem.UpdatedAt().Unix(),
		}
	}
	return memoryBanks
}
