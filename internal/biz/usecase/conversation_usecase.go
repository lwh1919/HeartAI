package usecase

import (
	"context"
	"fmt"
	"log/slog"

	"demo/internal/biz/domain/dialogue"
	"demo/internal/infra/configkv"
	"demo/internal/infra/conversation"
	"demo/pkg/config"

	"github.com/google/uuid"
)

// ConversationUsecase 对话用例（应用服务层）
// 职责：统一编排对话会话和轮次处理
// 原则：薄的编排层，不包含业务规则（业务规则在 Domain）
type ConversationUsecase struct {
	characterUsecase   *CharacterUsecase
	memoryUsecase      *MemoryUsecase
	conversationEngine *conversation.ConversationEngine
	configClient       *configkv.Client
	logger             *slog.Logger
}

// NewConversationUsecase 创建对话用例
func NewConversationUsecase(
	characterUsecase *CharacterUsecase,
	memoryUsecase *MemoryUsecase,
	conversationEngine *conversation.ConversationEngine,
	configClient *configkv.Client,
	logger *slog.Logger,
) *ConversationUsecase {
	return &ConversationUsecase{
		characterUsecase:   characterUsecase,
		memoryUsecase:      memoryUsecase,
		conversationEngine: conversationEngine,
		configClient:       configClient,
		logger:             logger,
	}
}

// ============ 对话会话管理 ============

// StartDialogue 创建对话会话
// 编排步骤：
// 1. 加载角色
// 2. 构建系统提示词（包含记忆）
// 3. 创建 Dialogue 聚合根
func (uc *ConversationUsecase) StartDialogue(
	ctx context.Context,
	userID, characterID uuid.UUID,
	clientTimezone string,
) (*dialogue.RealtimeDialogue, error) {
	logger := uc.logger.With(
		slog.String("user_id", userID.String()),
		slog.String("character_id", characterID.String()),
	)

	logger.InfoContext(ctx, "Starting dialogue")

	// 1. 加载角色
	character, err := uc.characterUsecase.GetByID(ctx, characterID)
	if err != nil {
		return nil, fmt.Errorf("get character: %w", err)
	}

	// 2. 构建系统提示词（包含记忆）
	systemPrompt, err := uc.memoryUsecase.BuildSystemPrompt(
		ctx,
		character.SystemPrompt(),     // basePrompt
		string(character.Language()), // characterLanguage
		characterID,
		userID,
		clientTimezone,
	)
	if err != nil {
		return nil, fmt.Errorf("build system prompt: %w", err)
	}

	// 3. 创建 Dialogue 聚合根
	realtimeDialogue := dialogue.NewRealtimeDialogue(userID, characterID, character)
	realtimeDialogue.SetSystemPrompt(systemPrompt)

	logger.InfoContext(ctx, "Dialogue started",
		slog.String("dialogue_id", realtimeDialogue.ID().String()))

	return realtimeDialogue, nil
}

// EndDialogue 结束对话会话
// 编排步骤：
// 1. 调用领域行为结束对话
// 2. 触发记忆整合
func (uc *ConversationUsecase) EndDialogue(
	ctx context.Context,
	dialogue *dialogue.RealtimeDialogue,
) error {
	logger := uc.logger.With(
		slog.String("dialogue_id", dialogue.ID().String()),
		slog.String("user_id", dialogue.UserID().String()),
		slog.String("character_id", dialogue.CharacterID().String()),
	)

	logger.InfoContext(ctx, "Ending dialogue")

	// 1. 调用领域行为结束对话
	if err := dialogue.End(); err != nil {
		return fmt.Errorf("end dialogue: %w", err)
	}

	// 2. 触发记忆整合
	messages := dialogue.GetConversationMessages()

	if err := uc.memoryUsecase.OnPipelineStop(
		ctx,
		dialogue.CharacterID(),
		dialogue.UserID(),
		messages,
	); err != nil {
		logger.WarnContext(ctx, "Failed to consolidate memory after dialogue ended",
			slog.String("error", err.Error()))
	}

	logger.InfoContext(ctx, "Dialogue ended",
		slog.Int("turn_count", dialogue.GetTurnCount()))

	return nil
}

// ============ 对话轮次处理 ============

// ProcessUserInput 处理用户输入（音频或文本）
// 编排步骤：
// 1. 调用领域行为：创建新 Turn
// 2. 获取配置（VLM 提示词）
// 3. 委托 ConversationEngine 处理（技术细节）
// 4. 消费响应，更新领域对象状态
func (uc *ConversationUsecase) ProcessUserInput(
	ctx context.Context,
	dialogue *dialogue.RealtimeDialogue,
	sessionCtx *conversation.SessionContext,
	audioURL, imageURL string,
) (<-chan conversation.TurnResponse, error) {
	logger := uc.logger.With(
		slog.String("dialogue_id", dialogue.ID().String()),
	)

	logger.InfoContext(ctx, "Processing user input",
		slog.Bool("has_audio", audioURL != ""),
		slog.Bool("has_image", imageURL != ""))

	// 1. 调用领域行为：创建新 Turn
	turn, err := dialogue.StartNewTurn(audioURL, imageURL)
	if err != nil {
		return nil, fmt.Errorf("start new turn: %w", err)
	}

	logger.InfoContext(ctx, "New turn created",
		slog.String("turn_id", turn.ID().String()))

	// 2. 获取 VLM 提示词（应用层职责）
	vlmPrompt := uc.getVLMPrompt(ctx)

	// 3. 获取对话历史
	conversationMessages := dialogue.GetConversationMessages()

	// 4. 委托 ConversationEngine 处理（技术细节）
	engineResponseChan, err := uc.conversationEngine.ProcessTurn(
		conversation.TurnProcessingParams{
			Ctx:          ctx,
			ConnCtx:      ctx,
			Turn:         turn,
			SystemPrompt: dialogue.SystemPrompt(),
			Messages:     conversationMessages,
			VLMPrompt:    vlmPrompt,
		},
		sessionCtx,
	)
	if err != nil {
		return nil, fmt.Errorf("process turn: %w", err)
	}

	// 5. 创建应用层响应 channel，消费基础设施层响应
	usecaseResponseChan := make(chan conversation.TurnResponse, 10)
	go uc.consumeEngineResponse(ctx, engineResponseChan, usecaseResponseChan, turn, logger)

	return usecaseResponseChan, nil
}

// InterruptCurrentTurn 打断当前轮次
// 编排步骤：调用领域行为打断轮次
func (uc *ConversationUsecase) InterruptCurrentTurn(
	dialogue *dialogue.RealtimeDialogue,
) error {
	logger := uc.logger.With(
		slog.String("dialogue_id", dialogue.ID().String()),
	)

	logger.Info("Interrupting current turn")

	// 调用领域行为
	if err := dialogue.InterruptCurrentTurn(); err != nil {
		return fmt.Errorf("interrupt turn: %w", err)
	}

	logger.Info("Turn interrupted successfully")
	return nil
}

// getVLMPrompt 获取 VLM 提示词（私有辅助方法）
func (uc *ConversationUsecase) getVLMPrompt(ctx context.Context) string {
	if uc.configClient == nil {
		return config.DefaultVLMPrompt
	}

	return uc.configClient.FetchWithDefault(
		ctx,
		string(configkv.VLMPromptKey),
		config.DefaultVLMPrompt,
	)
}

// consumeEngineResponse 消费 Engine 响应，更新领域对象（私有方法）
func (uc *ConversationUsecase) consumeEngineResponse(
	ctx context.Context,
	engineChan <-chan conversation.TurnResponse,
	usecaseChan chan<- conversation.TurnResponse,
	turn *dialogue.Turn,
	logger *slog.Logger,
) {
	defer close(usecaseChan)

	for response := range engineChan {
		// ✅ 应用层更新领域对象状态
		if response.ASRResult != "" {
			turn.SetASRResult(response.ASRResult)
			logger.InfoContext(ctx, "ASR result updated in Turn",
				slog.String("result", response.ASRResult))
		}
		if response.LLMComplete != "" {
			turn.SetLLMResponse(response.LLMComplete)
			logger.InfoContext(ctx, "LLM response updated in Turn",
				slog.Int("length", len(response.LLMComplete)))
		}
		if response.VLMResult != "" {
			turn.SetVLMResult(response.VLMResult)
			logger.InfoContext(ctx, "VLM result updated in Turn",
				slog.String("result", response.VLMResult))
		}
		if response.IsLast && len(response.TTSComplete) > 0 {
			turn.SetTTSAudio(response.TTSComplete)
			logger.InfoContext(ctx, "TTS audio updated in Turn",
				slog.Int("size", len(response.TTSComplete)))
		}

		// 转发给协议层
		usecaseChan <- response
	}
}
