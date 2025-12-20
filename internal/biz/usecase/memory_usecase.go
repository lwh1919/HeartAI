package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"demo/internal/biz/domain/memory"
	"demo/internal/biz/repo"
	"demo/internal/biz/service"
	"demo/internal/infra/configkv"
	"demo/pkg/config"

	"github.com/google/uuid"
	"github.com/openai/openai-go"
)

// MemoryUsecase 记忆用例（应用服务）
// 职责：编排领域对象和 Repository，处理跨聚合根业务，事务管理
// 原则：变薄，不包含业务逻辑，只负责编排
type MemoryUsecase struct {
	repo       repo.MemoryRepo      // Repository 接口
	summarizer memory.Summarizer    // 领域服务
	config     service.ConfigClient // 外部服务
	logger     *slog.Logger
}

// NewMemoryUsecase 创建 Memory 用例
func NewMemoryUsecase(
	memoryRepo repo.MemoryRepo,
	summarizer memory.Summarizer,
	config service.ConfigClient,
	logger *slog.Logger,
) *MemoryUsecase {
	return &MemoryUsecase{
		repo:       memoryRepo,
		summarizer: summarizer,
		config:     config,
		logger:     logger,
	}
}

// OnPipelineStop 对话结束时整合记忆（用例方法）
// 注意：这里只是编排，核心逻辑在 Memory 领域对象中
func (uc *MemoryUsecase) OnPipelineStop(
	ctx context.Context,
	characterID, userID uuid.UUID,
	messages []openai.ChatCompletionMessageParamUnion,
) error {
	// 使用独立的 context，带超时保护（30秒）
	// 即使 WebSocket 断开，记忆摘要也会继续执行
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	uc.logger.InfoContext(ctx, "Starting memory consolidation (independent context)",
		"character_id", characterID.String(),
		"user_id", userID.String())

	// 1. 加载聚合根（通过 Repository）
	mem, err := uc.repo.Get(ctx, userID, characterID)
	if err != nil {
		return fmt.Errorf("get memory: %w", err)
	}

	// 2. 调用领域对象的业务方法（核心业务逻辑在领域对象内）
	if err := mem.ConsolidateFromConversation(ctx, messages, uc.summarizer); err != nil {
		return fmt.Errorf("consolidate memory: %w", err)
	}

	// 3. 持久化聚合根（通过 Repository）
	if err := uc.repo.Save(ctx, mem); err != nil {
		return fmt.Errorf("save memory: %w", err)
	}

	uc.logger.InfoContext(ctx, "Memory consolidation completed",
		"character_id", characterID.String(),
		"user_id", userID.String(),
		"long_term_len", len(mem.LongTermMemory()),
		"last_round_len", len(mem.LastRoundMemory()))

	return nil
}

// BuildSystemPrompt 构建系统提示词（用例方法）
// 编排：加载记忆 → 调用领域对象方法 → 返回结果
func (uc *MemoryUsecase) BuildSystemPrompt(
	ctx context.Context,
	basePrompt string,
	characterLanguage string,
	characterID, userID uuid.UUID,
	timezone string,
) (string, error) {
	// 1. 加载聚合根
	mem, err := uc.repo.Get(ctx, userID, characterID)
	if err != nil {
		// 出错时降级：返回基础提示词
		uc.logger.WarnContext(ctx, "Failed to load memory, using base prompt",
			"error", err.Error())
		return basePrompt, nil
	}

	// 2. 从配置中获取对话提示词模板（外部服务）
	dialogPromptTemplate := uc.config.FetchWithDefault(
		ctx,
		string(configkv.DialogPromptKey),
		config.DefaultDialogSystemPrompt,
	)

	// 3. 构建完整的系统提示词
	// 格式：对话模板 + 角色人设 + 记忆上下文
	var sb strings.Builder

	// 写入对话模板（如果有）
	if dialogPromptTemplate != "" {
		sb.WriteString(dialogPromptTemplate)
		sb.WriteString("\n\n")
	}

	// 写入角色人设（basePrompt）
	sb.WriteString(basePrompt)

	// 调用领域对象方法，注入记忆上下文
	enrichedPrompt := mem.BuildEnrichedPrompt(sb.String(), timezone)

	uc.logger.DebugContext(ctx, "System prompt built",
		"character_id", characterID.String(),
		"user_id", userID.String(),
		"has_memory", mem.LongTermMemory() != "")

	return enrichedPrompt, nil
}

// GenerateGreetingPrompt 生成打招呼提示词（用例方法）
// 跨领域编排：配置服务 + 记忆领域对象
func (uc *MemoryUsecase) GenerateGreetingPrompt(
	ctx context.Context,
	characterID, userID uuid.UUID,
	timezone string,
) (string, error) {
	// 1. 加载聚合根
	mem, err := uc.repo.Get(ctx, userID, characterID)
	if err != nil {
		return "", fmt.Errorf("get memory: %w", err)
	}

	// 2. 业务规则判断（在领域对象内）
	if !mem.CanGreet() {
		uc.logger.DebugContext(ctx, "No greeting needed: no previous conversation")
		return "", nil
	}

	// 3. 获取外部配置（打招呼模板）
	template := uc.config.FetchWithDefault(
		ctx,
		string(configkv.GreetingPromptKey),
		config.DefaultGreetingPrompt,
	)

	// 4. 使用领域对象提供的上下文填充模板
	greetingContext := mem.GetGreetingContext()

	// 简单的模板替换（实际项目中可使用模板引擎）
	prompt := strings.ReplaceAll(template, "{last_round_summary}", greetingContext)
	prompt = strings.ReplaceAll(prompt, "{client_timezone}", timezone)

	uc.logger.DebugContext(ctx, "Generated greeting prompt",
		"character_id", characterID.String(),
		"user_id", userID.String())

	return prompt, nil
}

// GetMemoryDetail 获取记忆详情（查询用例）
func (uc *MemoryUsecase) GetMemoryDetail(
	ctx context.Context,
	userID, characterID uuid.UUID,
) (*memory.Memory, error) {
	mem, err := uc.repo.Get(ctx, userID, characterID)
	if err != nil {
		return nil, fmt.Errorf("get memory: %w", err)
	}

	return mem, nil
}

// ListMemoriesByUser 查询用户的所有记忆（列表查询用例）
func (uc *MemoryUsecase) ListMemoriesByUser(
	ctx context.Context,
	userID uuid.UUID,
	page, pageSize int,
) ([]*memory.Memory, int, error) {
	memories, total, err := uc.repo.List(ctx, repo.MemoryListFilters{
		UserID:   userID,
		Page:     page,
		PageSize: pageSize,
	})

	if err != nil {
		return nil, 0, fmt.Errorf("list memories: %w", err)
	}

	return memories, total, nil
}

// ListMemoriesByCharacter 查询角色的所有记忆（列表查询用例）
func (uc *MemoryUsecase) ListMemoriesByCharacter(
	ctx context.Context,
	characterID uuid.UUID,
	page, pageSize int,
) ([]*memory.Memory, int, error) {
	memories, total, err := uc.repo.List(ctx, repo.MemoryListFilters{
		CharacterID: characterID,
		Page:        page,
		PageSize:    pageSize,
	})

	if err != nil {
		return nil, 0, fmt.Errorf("list memories: %w", err)
	}

	return memories, total, nil
}
