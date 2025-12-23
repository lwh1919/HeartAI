package usecase

import (
	"context"
	"fmt"
	"log/slog"

	"demo/internal/biz/domain/core/conversation"
	"demo/internal/biz/ports"
	"demo/internal/infra/configkv"
	"demo/pkg/config"

	"github.com/google/uuid"
)

// Conversation 对话用例（应用层）
// 职责：创建+启动，不持有Session对象
//
// DDD定位：应用层服务
// 职责：
// 1. 生命周期编排（创建Session和Runtime）
// 2. 服务组合（协调Character、Memory、Runtime）
// 3. 无业务规则（业务规则在领域层）
type Conversation struct {
	characterUsecase *Character
	memoryUsecase    *Memory
	configClient     ports.ConfigClient
	logger           *slog.Logger

	// Runtime工厂（用于创建Runtime）
	runtimeFactory func(characterID uuid.UUID) (ports.ConversationRuntime, error)
}

// NewConversation 创建对话用例
func NewConversation(
	characterUsecase *Character,
	memoryUsecase *Memory,
	runtimeFactory func(characterID uuid.UUID) (ports.ConversationRuntime, error),
	configClient ports.ConfigClient,
	logger *slog.Logger,
) *Conversation {
	return &Conversation{
		characterUsecase: characterUsecase,
		memoryUsecase:    memoryUsecase,
		runtimeFactory:   runtimeFactory,
		configClient:     configClient,
		logger:           logger,
	}
}

// ============ 对话会话管理 ============

// CreateSession 创建会话（应用层编排）⭐
// 返回Session给接口层持有
// 关键：Runtime的创建也在这里完成
//
// 编排步骤：
// 1. 加载角色
// 2. 构建系统提示词（包含记忆）
// 3. 创建Runtime（技术资源）
// 4. 创建Session（注入Runtime）
func (uc *Conversation) CreateSession(
	ctx context.Context,
	userID, characterID uuid.UUID,
	clientTimezone string,
) (*conversation.ConversationSession, error) {
	logger := uc.logger.With(
		slog.String("user_id", userID.String()),
		slog.String("character_id", characterID.String()),
	)

	logger.InfoContext(ctx, "Creating session")

	// 1. 加载角色
	character, err := uc.characterUsecase.GetByID(ctx, characterID)
	if err != nil {
		return nil, fmt.Errorf("get character: %w", err)
	}

	// 2. 构建系统提示词（包含记忆）
	systemPrompt, err := uc.memoryUsecase.BuildSystemPrompt(
		ctx,
		character.SystemPrompt(),
		string(character.Language()),
		characterID,
		userID,
		clientTimezone,
	)
	if err != nil {
		return nil, fmt.Errorf("build system prompt: %w", err)
	}

	// 3. 创建Runtime（技术资源）⭐
	// 应用层负责创建，领域层只持有接口
	runtime, err := uc.runtimeFactory(characterID)
	if err != nil {
		return nil, fmt.Errorf("create runtime: %w", err)
	}

	// 4. 创建Session（注入Runtime）⭐
	session := conversation.NewConversationSession(
		userID,
		characterID,
		systemPrompt,
		runtime, // 注入技术能力
	)

	logger.InfoContext(ctx, "Session created",
		slog.String("session_id", session.ID().String()))

	return session, nil
}

// CloseSession 关闭会话（应用层编排）
// 在Session关闭后，触发记忆整合
//
// 编排步骤：
// 1. 关闭Session（Session自己管理生命周期）
// 2. 整合记忆（应用层职责）
func (uc *Conversation) CloseSession(
	ctx context.Context,
	session *conversation.ConversationSession,
) error {
	logger := uc.logger.With(
		slog.String("session_id", session.ID().String()),
		slog.String("user_id", session.UserID().String()),
		slog.String("character_id", session.CharacterID().String()),
	)

	logger.InfoContext(ctx, "Closing session")

	// 1. 关闭Session（Session自己管理生命周期）⭐
	if err := session.Close(); err != nil {
		return fmt.Errorf("close session: %w", err)
	}

	// 2. 整合记忆（应用层职责）
	if session.TurnCount() > 0 {
		messages := session.Messages()
		err := uc.memoryUsecase.OnPipelineStop(
			ctx,
			session.CharacterID(),
			session.UserID(),
			messages,
		)
		if err != nil {
			logger.WarnContext(ctx, "Failed to consolidate memory",
				slog.String("error", err.Error()))
		}
	}

	logger.InfoContext(ctx, "Session closed",
		slog.Int("turn_count", session.TurnCount()))

	return nil
}

// GenerateGreeting 生成打招呼（应用层编排）
// 返回空字符串表示无需打招呼
func (uc *Conversation) GenerateGreeting(
	ctx context.Context,
	session *conversation.ConversationSession,
	clientLanguage, clientTimezone string,
) (string, error) {
	return uc.memoryUsecase.GenerateGreetingPrompt(
		ctx,
		session.CharacterID(),
		session.UserID(),
		clientTimezone,
	)
}

// ProcessSpeechForSession 处理语音输入（应用层编排）
//
// 职责：
// 1. 获取技术配置（vlmPrompt）
// 2. 调用领域层处理
//
// 这是应用层的"齿轮"角色，编排技术配置和业务逻辑
func (uc *Conversation) ProcessSpeechForSession(
	ctx context.Context,
	session *conversation.ConversationSession,
	audioURL string,
	imageURL string,
) (<-chan ports.RuntimeEvent, error) {
	// 应用层编排：获取技术配置
	vlmPrompt := uc.getVLMPrompt(ctx)

	// 调用领域层处理
	return session.ProcessSpeech(ctx, audioURL, imageURL, vlmPrompt)
}

// ProcessTextForSession 处理文本输入（应用层编排）
//
// 职责：
// 1. 获取技术配置（vlmPrompt）
// 2. 调用领域层处理文本
//
// 与 ProcessSpeechForSession 的区别：跳过 ASR
func (uc *Conversation) ProcessTextForSession(
	ctx context.Context,
	session *conversation.ConversationSession,
	userText string,
	imageURL string,
) (<-chan ports.RuntimeEvent, error) {
	// 应用层编排：获取技术配置
	vlmPrompt := uc.getVLMPrompt(ctx)

	// 调用领域层处理
	return session.ProcessText(ctx, userText, imageURL, vlmPrompt)
}

// getVLMPrompt 获取 VLM 提示词（私有辅助方法）
func (uc *Conversation) getVLMPrompt(ctx context.Context) string {
	return uc.configClient.FetchWithDefault(
		ctx,
		string(configkv.VLMPromptKey),
		config.DefaultVLMPrompt,
	)
}
