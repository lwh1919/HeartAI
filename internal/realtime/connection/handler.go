package connection

import (
	"context"
	"fmt"
	"log/slog"

	"demo/ent"
	"demo/internal/configkv"
	"demo/internal/pipeline/asr"
	"demo/internal/pipeline/interfaces"
	"demo/internal/pipeline/llm"
	"demo/internal/pipeline/tts"
	"demo/internal/pipeline/vlm"
	"demo/internal/services/character"
	"demo/internal/services/memory"

	"github.com/google/uuid"
)

// ConnectionHandler 连接处理器 - 管理WebSocket连接级别的资源
// 核心职责：为每个WebSocket连接提供AI客户端的生命周期管理和角色配置
// 设计模式：门面模式（Facade Pattern），封装复杂的AI客户端初始化逻辑
// 生命周期：当用户连接到某个角色时创建 → WebSocket连接关闭时销毁
type ConnectionHandler struct {
	// AI Clients（连接级复用）
	asrClient interfaces.ASRClient
	llmClient interfaces.LLMClient
	ttsClient interfaces.TTSClient
	vlmClient interfaces.VLMClient

	// 角色配置
	character *ent.Character
	userID    uuid.UUID

	// 服务层和配置客户端
	characterService *character.CharacterService
	memoryService    *memory.MemoryService
	configClient     *configkv.Client // 配置客户端

	logger *slog.Logger
}

// NewConnectionHandlerParams 创建参数
type NewConnectionHandlerParams struct {
	Logger           *slog.Logger
	CharacterService *character.CharacterService
	MemoryService    *memory.MemoryService
	ConfigClient     *configkv.Client // 配置客户端（可选）
}

// NewConnectionHandler 创建连接处理器
func NewConnectionHandler(params NewConnectionHandlerParams) *ConnectionHandler {
	return &ConnectionHandler{
		logger:           params.Logger,
		characterService: params.CharacterService,
		memoryService:    params.MemoryService,
		configClient:     params.ConfigClient,
	}
}

// LoadCharacter 加载角色并初始化 AI Clients
func (h *ConnectionHandler) LoadCharacter(ctx context.Context, characterID string) error {
	// 解析 UUID
	charUUID, err := uuid.Parse(characterID)
	if err != nil {
		return fmt.Errorf("invalid character ID: %w", err)
	}

	// 通过 Service 层加载角色（自动处理软删除过滤）
	character, err := h.characterService.GetByID(ctx, charUUID)
	if err != nil {
		return fmt.Errorf("failed to load character: %w", err)
	}

	h.character = character

	// 创建 AI Clients（从环境变量）
	h.asrClient, err = asr.NewASRClient(h.logger)
	if err != nil {
		return fmt.Errorf("failed to create ASR client: %w", err)
	}

	h.llmClient, err = llm.NewLLMClient(h.logger)
	if err != nil {
		return fmt.Errorf("failed to create LLM client: %w", err)
	}

	h.ttsClient, err = tts.NewTTSClient(h.logger)
	if err != nil {
		return fmt.Errorf("failed to create TTS client: %w", err)
	}

	h.vlmClient, err = vlm.NewVLMClient(h.logger)
	if err != nil {
		return fmt.Errorf("failed to create VLM client: %w", err)
	}

	h.logger.Info("Character loaded and AI clients initialized",
		slog.String("character_id", characterID),
		slog.String("character_name", character.Name))

	return nil
}

// InitClients 初始化 AI Clients（TTS 和 LLM 需要连接级初始化）
func (h *ConnectionHandler) InitClients(ctx context.Context, connID string) error {
	// 初始化 TTS
	h.ttsClient.Init(interfaces.TTSClientParams{
		Ctx:   ctx,
		ReqID: connID,
	})

	// 初始化 LLM（使用角色的 system prompt）
	basePrompt := "你是一个友好的AI助手。"
	if h.character != nil && h.character.SystemPrompt != "" {
		basePrompt = h.character.SystemPrompt
	}

	// 使用 Memory Service 集成记忆和时区
	systemPrompt := basePrompt
	if h.memoryService != nil && h.userID != uuid.Nil && h.character != nil {
		clientTimezone := memory.GetCurrentTimezone()
		// 获取角色语言，默认为 en-US
		characterLanguage := string(h.character.Language)
		if characterLanguage == "" {
			characterLanguage = "en-US"
		}
		enrichedPrompt, err := h.memoryService.BuildSystemPrompt(
			ctx,
			basePrompt,           // characterPersonality
			characterLanguage,    // characterLanguage
			h.character.ID,       // characterID
			h.userID,             // userID
			clientTimezone,       // clientTimezone
		)
		if err != nil {
			h.logger.WarnContext(ctx, "Failed to build system prompt with memory, using base prompt",
				slog.String("error", err.Error()))
		} else {
			systemPrompt = enrichedPrompt
		}
	}

	h.llmClient.Init(interfaces.LLMClientParams{
		Ctx:          ctx,
		SystemPrompt: systemPrompt,
		ReqID:        connID,
	})

	h.logger.Info("AI clients initialized",
		slog.String("conn_id", connID))

	return nil
}

// GetASRClient 获取 ASR 客户端
func (h *ConnectionHandler) GetASRClient() interfaces.ASRClient {
	return h.asrClient
}

// GetLLMClient 获取 LLM 客户端
func (h *ConnectionHandler) GetLLMClient() interfaces.LLMClient {
	return h.llmClient
}

// GetTTSClient 获取 TTS 客户端
func (h *ConnectionHandler) GetTTSClient() interfaces.TTSClient {
	return h.ttsClient
}

// GetVLMClient 获取 VLM 客户端
func (h *ConnectionHandler) GetVLMClient() interfaces.VLMClient {
	return h.vlmClient
}

// GetCharacter 获取角色
func (h *ConnectionHandler) GetCharacter() *ent.Character {
	return h.character
}

// GetUserID 获取用户 ID
func (h *ConnectionHandler) GetUserID() uuid.UUID {
	return h.userID
}

// SetUserID 设置用户 ID
func (h *ConnectionHandler) SetUserID(userID uuid.UUID) {
	h.userID = userID
}

// GetMemoryService 获取 Memory Service
func (h *ConnectionHandler) GetMemoryService() *memory.MemoryService {
	return h.memoryService
}

// GetConfigClient 获取配置客户端
func (h *ConnectionHandler) GetConfigClient() *configkv.Client {
	return h.configClient
}
