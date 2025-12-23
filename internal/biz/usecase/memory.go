package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"demo/internal/biz/domain/core/memory"
	"demo/internal/biz/ports"
	"demo/internal/biz/repo"
	"demo/internal/infra/ai/interfaces"
	"demo/internal/infra/ai/llm"
	"demo/internal/infra/configkv"
	"demo/pkg/config"

	"github.com/google/uuid"
	"github.com/openai/openai-go"
)

// Memory 记忆用例（应用服务）
// 职责：编排领域对象和 Repository，处理跨聚合根业务，事务管理
// 原则：变薄，不包含业务逻辑，只负责编排
type Memory struct {
	repo                repo.MemoryRepo                    // Repository 接口
	llmFactory          ports.LLMClientFactory             // LLM 客户端工厂接口
	config              ports.ConfigClient                 // 外部服务
	messageFilter       *memory.MessageFilter              // 消息过滤器（领域服务）
	summaryInterpreter  *memory.SummaryInterpreter         // 摘要解释器（领域服务）
	consolidationPolicy *memory.ConsolidationFailurePolicy // 整合失败策略（领域服务）
	logger              *slog.Logger
}

// NewMemory 创建 Memory 用例
func NewMemory(
	memoryRepo repo.MemoryRepo,
	llmFactory ports.LLMClientFactory,
	config ports.ConfigClient,
	logger *slog.Logger,
) *Memory {
	return &Memory{
		repo:                memoryRepo,
		llmFactory:          llmFactory,
		config:              config,
		messageFilter:       memory.NewMessageFilter(),
		summaryInterpreter:  memory.NewSummaryInterpreter(),
		consolidationPolicy: memory.NewConsolidationFailurePolicy(),
		logger:              logger,
	}
}

// OnPipelineStop 对话结束时整合记忆（用例方法）
// 职责：编排领域服务、仓储和外部服务，不包含业务逻辑
func (uc *Memory) OnPipelineStop(
	_ context.Context,
	characterID, userID uuid.UUID,
	messages []openai.ChatCompletionMessageParamUnion,
) error {
	// 使用独立的 context，带超时保护（30秒）
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	uc.logger.InfoContext(ctx, "Starting memory consolidation",
		"character_id", characterID.String(),
		"user_id", userID.String())

	// 1. 加载聚合根
	mem, err := uc.repo.Get(ctx, userID, characterID)
	if err != nil {
		return fmt.Errorf("get memory: %w", err)
	}

	// 2. 使用领域服务过滤消息（业务规则在领域层）
	validMessages := uc.messageFilter.FilterForMemory(messages)
	if len(validMessages) == 0 {
		uc.logger.DebugContext(ctx, "No valid messages to consolidate")
		return nil
	}

	// 3. 从 KV 配置获取提示词
	lastRoundPrompt := uc.config.FetchWithDefault(
		ctx,
		string(configkv.MemoryLastRoundPromptKey),
		config.DefaultSummarizeLastRoundPrompt,
	)
	consolidatePrompt := uc.config.FetchWithDefault(
		ctx,
		string(configkv.MemorySummaryPromptKey),
		config.DefaultConsolidateMemoryPrompt,
	)

	// 4. 创建 LLM 客户端（通过接口）
	llmClient, err := uc.llmFactory.CreateLLM(nil)
	if err != nil {
		uc.logger.ErrorContext(ctx, "Failed to create LLM client", slog.String("error", err.Error()))
		return nil // 摘要失败不阻止流程
	}

	// 5. 应用层编排：生成最近一轮摘要
	lastRoundSummary, err := uc.summarizeConversation(
		ctx, llmClient, lastRoundPrompt, validMessages,
	)
	if err != nil {
		uc.logger.WarnContext(ctx, "Failed to summarize last round", slog.String("error", err.Error()))
		lastRoundSummary = "" // 失败时继续，只是不更新摘要
	}

	// 6. 应用层编排：整合长期记忆（只有当前轮有内容时才整合）
	var consolidatedMemory string
	if lastRoundSummary != "" {
		consolidatedMemory, err = uc.consolidateLongTermMemory(
			ctx, llmClient, consolidatePrompt, mem.LongTermMemory(), validMessages,
		)
		if err != nil {
			uc.logger.WarnContext(ctx, "Failed to consolidate memory", slog.String("error", err.Error()))
			consolidatedMemory = mem.LongTermMemory() // 失败时保持原有记忆
		}
	}
	// 7. 调用领域对象更新状态
	mem.ConsolidateFromConversation(lastRoundSummary, consolidatedMemory)

	slog.Info("验证记忆是否总结", slog.String("lastRoundSummary", lastRoundSummary), slog.String("consolidatedMemory", consolidatedMemory))

	// 8. 持久化聚合根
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
// 编排：加载记忆 → 替换占位符 → 返回结果
func (uc *Memory) BuildSystemPrompt(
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

	// 3. 构建记忆内容
	var memoryContent string
	if mem.LongTermMemory() != "" {
		memoryContent = mem.LongTermMemory()
		if mem.LastRoundMemory() != "" {
			memoryContent += "\n\n【上次对话】\n" + mem.LastRoundMemory()
		}
	} else {
		memoryContent = "N/A (首次对话)"
	}

	// 4. 替换占位符（支持两种格式兼容旧配置）
	prompt := dialogPromptTemplate
	// 替换 ${character_language}
	prompt = strings.ReplaceAll(prompt, "${character_language}", characterLanguage)
	// 替换 ${personality} / $personality$ （角色人设）
	prompt = strings.ReplaceAll(prompt, "${personality}", basePrompt)
	// 替换 ${memory} / $memory$ （记忆内容）
	prompt = strings.ReplaceAll(prompt, "${memory}", memoryContent)

	// 5. 追加当前时间
	prompt += fmt.Sprintf("\n\n---\n# Current Time:\n%s", timezone)

	uc.logger.DebugContext(ctx, "System prompt built",
		"character_id", characterID.String(),
		"user_id", userID.String(),
		"has_memory", mem.LongTermMemory() != "")

	return prompt, nil
}

// GenerateGreetingPrompt 生成打招呼提示词（用例方法）
// 跨领域编排：配置服务 + 记忆领域对象
func (uc *Memory) GenerateGreetingPrompt(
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

	llmClient, err := uc.llmFactory.CreateLLM(nil)

	prompt, err = llm.CreateChatCompletionSync(ctx, llmClient, []openai.ChatCompletionMessageParamUnion{openai.SystemMessage(prompt)})

	if err != nil {
		return "", err
	}

	return prompt, nil
}

// ListMemoriesByCharacter 查询角色的所有记忆（列表查询用例）
// 注意：此方法仅用于测试，生产环境通过 Character API 访问记忆
func (uc *Memory) ListMemoriesByCharacter(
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

// summarizeConversation 摘要对话内容（应用层编排）
// 职责：调用 LLM 生成摘要，使用领域服务解释结果
func (uc *Memory) summarizeConversation(
	ctx context.Context,
	llmClient interfaces.LLMClient,
	systemPrompt string,
	messages []openai.ChatCompletionMessageParamUnion,
) (string, error) {
	// 1. 技术转换：格式化消息为文本
	messagesText := llm.ExtractMessagesText(messages)

	// 2. 技术转换：构建摘要提示词（替换占位符，支持两种格式兼容旧配置）
	prompt := strings.ReplaceAll(systemPrompt, "${messages}", messagesText)
	prompt = strings.ReplaceAll(prompt, "$messages$", messagesText) // 兼容旧格式

	// 3. 外部服务调用：调用 LLM 获取摘要
	result, err := llm.CreateChatCompletionSync(ctx, llmClient, []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(prompt),
	})
	if err != nil {
		return "", err
	}

	// 4. 使用领域服务解释结果（业务规则在领域层）
	summary, shouldSkip := uc.summaryInterpreter.InterpretSummaryResult(result)
	if shouldSkip {
		return "", nil // 不值得记忆
	}

	return summary, nil
}

// consolidateLongTermMemory 整合长期记忆（应用层编排）
// 职责：调用 LLM 整合记忆，使用领域策略处理失败
func (uc *Memory) consolidateLongTermMemory(
	ctx context.Context,
	llmClient interfaces.LLMClient,
	systemPrompt string,
	existingMemory string,
	messages []openai.ChatCompletionMessageParamUnion,
) (string, error) {
	// 1. 技术转换：格式化消息为文本
	messagesText := llm.ExtractMessagesText(messages)

	// 2. 技术转换：构建整合提示词（替换多个占位符，支持两种格式兼容旧配置）
	prompt := strings.ReplaceAll(systemPrompt, "${memory}", existingMemory)
	prompt = strings.ReplaceAll(prompt, "${messages}", messagesText)

	// 3. 外部服务调用：调用 LLM 整合记忆
	result, err := llm.CreateChatCompletionSync(ctx, llmClient, []openai.ChatCompletionMessageParamUnion{
		openai.SystemMessage(prompt),
	})
	if err != nil {
		// 4. 使用领域策略处理失败（业务规则在领域层）
		if uc.consolidationPolicy.ShouldPreserveOnFailure() {
			uc.logger.WarnContext(ctx, "Consolidation failed, preserving existing memory",
				slog.String("error", err.Error()))
			return existingMemory, nil // 保留原记忆，不返回错误
		}
		return "", err
	}

	return result, nil
}
