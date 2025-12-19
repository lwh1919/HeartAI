package memory

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"demo/internal/config"
	"demo/internal/configkv"
	"demo/internal/models/memory"
	"demo/internal/pipeline/interfaces"
	"demo/internal/pipeline/llm"

	"github.com/google/uuid"
	"github.com/openai/openai-go"
)

type MemoryService struct {
	memoryModel  *memory.MemoryModel
	configClient *configkv.Client // 配置客户端
	logger       *slog.Logger
}

// NewMemoryService 创建 MemoryService
// configClient 可以为 nil，此时使用默认提示词
func NewMemoryService(memoryModel *memory.MemoryModel, logger *slog.Logger) *MemoryService {
	return &MemoryService{
		memoryModel:  memoryModel,
		configClient: nil, // 可选，延迟注入
		logger:       logger,
	}
}

// SetConfigClient 设置配置客户端（可选）
func (s *MemoryService) SetConfigClient(client *configkv.Client) {
	s.configClient = client
}

// createSummarizer 创建新的摘要生成器（每次调用都创建新的 LLM Client）
// 参考 backend-ng: Memory Service 在每次记忆整合时创建独立的 LLM Client
// 这样确保使用新的 context，不会被之前的连接取消影响
func (s *MemoryService) createSummarizer(ctx context.Context) (Summarizer, error) {
	// 创建独立的 LLM Client（用于记忆摘要）
	llmClient, err := llm.NewLLMClient(s.logger)
	if err != nil {
		return nil, fmt.Errorf("failed to create summarizer LLM client: %w", err)
	}

	// 使用传入的独立 context 初始化（不绑定连接）
	llmClient.Init(interfaces.LLMClientParams{
		Ctx:          ctx,
		SystemPrompt: "You are a memory summarizer. Analyze conversations and extract key facts.",
		ReqID:        "memory-summarizer",
	})

	s.logger.InfoContext(ctx, "Memory summarizer created")
	return NewLLMSummarizer(llmClient, s.logger), nil
}

// GenerateGreetingPrompt 生成打招呼提示词
func (s *MemoryService) GenerateGreetingPrompt(
	ctx context.Context,
	characterID, userID uuid.UUID,
	clientTimezone string,
) (string, error) {
	memoryBank, err := s.memoryModel.Get(ctx, memory.GetFilters{
		CharacterID: characterID,
		UserID:      userID,
	})
	if err != nil {
		return "", fmt.Errorf("failed to get memory: %w", err)
	}

	vars := map[string]string{
		"client_timezone": clientTimezone,
	}

	if memoryBank != nil && memoryBank.SummaryLastRound != "" {
		vars["last_round_summary"] = memoryBank.SummaryLastRound
	} else {
		vars["last_round_summary"] = "N/A"
	}

	// 从 ConfigKV 获取提示词模板，如果没有配置则使用默认值
	promptTemplate := s.getGreetingPromptTemplate(ctx)
	prompt := ReplaceVariables(promptTemplate, vars)

	s.logger.InfoContext(ctx, "Generated greeting prompt",
		slog.String("character_id", characterID.String()),
		slog.String("user_id", userID.String()),
		slog.Bool("has_memory", memoryBank != nil && memoryBank.SummaryLastRound != ""))

	return prompt, nil
}

// getGreetingPromptTemplate 获取打招呼提示词模板
func (s *MemoryService) getGreetingPromptTemplate(ctx context.Context) string {
	if s.configClient != nil {
		return s.configClient.FetchGreetingPrompt(ctx)
	}
	return config.DefaultGreetingPrompt
}

// OnPipelineStop 在 Pipeline 停止时调用，进行记忆整合
// 注意：使用独立的 context，不受连接关闭影响
// 参考 backend-ng/internal/grpc/services/realtime/memory/memory.go:OnPipelineStop
func (s *MemoryService) OnPipelineStop(
	_ context.Context, // 忽略传入的 context
	characterID, userID uuid.UUID,
	conversationMessages []openai.ChatCompletionMessageParamUnion, // 对话消息
) error {
	// 使用独立的 context，带超时保护（30秒）
	// 即使 WebSocket 断开，记忆摘要也会继续执行
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	s.logger.InfoContext(ctx, "Starting memory consolidation (independent context)",
		slog.String("character_id", characterID.String()),
		slog.String("user_id", userID.String()))

	// 创建独立的 Summarizer（每次都创建新的，使用新的 context）
	summarizer, err := s.createSummarizer(ctx)
	if err != nil {
		return fmt.Errorf("failed to create summarizer: %w", err)
	}

	// 1. 获取现有记忆（可能为空）
	memoryBank, err := s.memoryModel.Get(ctx, memory.GetFilters{
		CharacterID: characterID,
		UserID:      userID,
	})
	if err != nil {
		return fmt.Errorf("failed to get memory: %w", err)
	}

	existingMemory := ""
	if memoryBank != nil {
		existingMemory = memoryBank.SummaryMemories
	}

	// 2. 过滤对话历史（移除 system prompt 和 vision 消息）
	filteredMessages := filterConversationMessages(conversationMessages)

	if len(filteredMessages) == 0 {
		s.logger.InfoContext(ctx, "No conversation messages to consolidate")
		return nil
	}

	// 3. 生成当前轮对话摘要（使用 Summarizer）
	lastRoundSummary, err := s.summarizeLastRound(ctx, summarizer, filteredMessages)
	if err != nil && !errors.Is(err, ErrNoSummaryGenerated) {
		s.logger.ErrorContext(ctx, "Failed to summarize last round", slog.String("error", err.Error()))
	}
	// 如果返回 ErrNoSummaryGenerated，lastRoundSummary 为空字符串

	// 4. 整合长期记忆（使用 Summarizer）
	var consolidatedMemory string
	if lastRoundSummary != "" {
		consolidatedMemory, err = s.consolidateMemory(ctx, summarizer, existingMemory, filteredMessages)
		if err != nil && !errors.Is(err, ErrNoSummaryGenerated) {
			s.logger.ErrorContext(ctx, "Failed to consolidate memory", slog.String("error", err.Error()))
			consolidatedMemory = existingMemory
		} else if err == nil {
			// 成功整合
		} else {
			// ErrNoSummaryGenerated: 没有新信息，保留旧记忆
			consolidatedMemory = existingMemory
		}
	} else {
		consolidatedMemory = existingMemory
	}

	// 5. Upsert 记忆
	err = s.memoryModel.Upsert(ctx, memory.UpsertParams{
		CharacterID:      characterID,
		UserID:           userID,
		SummaryMemories:  consolidatedMemory,
		SummaryLastRound: lastRoundSummary,
	})
	if err != nil {
		return fmt.Errorf("failed to upsert memory: %w", err)
	}

	s.logger.InfoContext(ctx, "Memory consolidation completed",
		slog.String("character_id", characterID.String()),
		slog.String("user_id", userID.String()),
		slog.Int("last_round_len", len(lastRoundSummary)),
		slog.Int("consolidated_len", len(consolidatedMemory)))

	return nil
}

// summarizeLastRound 生成最近一轮对话摘要
// 使用 Summarizer 接口和占位符解析器
func (s *MemoryService) summarizeLastRound(
	ctx context.Context,
	summarizer Summarizer,
	messages []openai.ChatCompletionMessageParamUnion,
) (string, error) {
	// 从 ConfigKV 获取提示词模板
	promptTemplate := s.getLastRoundPromptTemplate(ctx)

	// 使用占位符解析器构建提示词
	prompt := ParseLastRoundPrompt(LastRoundParams{
		CharacterLanguage: "en-US", // TODO: 从角色配置读取
		Prompt:            promptTemplate,
		Messages:          messages,
	}, promptTemplate)

	s.logger.DebugContext(ctx, "Summarizing last round",
		slog.Int("messages_count", len(messages)),
		slog.Int("prompt_len", len(prompt)))

	// 使用 Summarizer 生成摘要
	summary, err := summarizer.Summarize(ctx, prompt)
	if err != nil {
		// ErrNoSummaryGenerated 表示对话不值得总结
		return "", err
	}

	s.logger.DebugContext(ctx, "Generated last round summary",
		slog.Int("summary_len", len(summary)))

	return summary, nil
}

// getLastRoundPromptTemplate 获取最近一轮摘要提示词模板
func (s *MemoryService) getLastRoundPromptTemplate(ctx context.Context) string {
	if s.configClient != nil {
		return s.configClient.FetchMemoryLastRoundPrompt(ctx)
	}
	return config.DefaultSummarizeLastRoundPrompt
}

// consolidateMemory 整合长期记忆
// 使用 Summarizer 接口和占位符解析器
func (s *MemoryService) consolidateMemory(
	ctx context.Context,
	summarizer Summarizer,
	existingMemory string,
	messages []openai.ChatCompletionMessageParamUnion,
) (string, error) {
	// 从 ConfigKV 获取提示词模板
	promptTemplate := s.getMemorySummaryPromptTemplate(ctx)

	// 使用占位符解析器构建提示词
	prompt := ParseSummarizeMessagesPrompt(SummarizeParams{
		CharacterLanguage: "en-US", // TODO: 从角色配置读取
		Prompt:            promptTemplate,
		Messages:          messages,
		LastSummary:       existingMemory,
	}, promptTemplate)

	s.logger.DebugContext(ctx, "Consolidating memory",
		slog.Int("existing_len", len(existingMemory)),
		slog.Int("messages_count", len(messages)),
		slog.Int("prompt_len", len(prompt)))

	// 使用 Summarizer 生成整合后的记忆
	consolidated, err := summarizer.Summarize(ctx, prompt)
	if err != nil {
		// ErrNoSummaryGenerated 表示没有新信息需要整合
		return existingMemory, err
	}

	s.logger.DebugContext(ctx, "Consolidated memory",
		slog.Int("old_len", len(existingMemory)),
		slog.Int("new_len", len(consolidated)))

	return consolidated, nil
}

// getMemorySummaryPromptTemplate 获取记忆整合提示词模板
func (s *MemoryService) getMemorySummaryPromptTemplate(ctx context.Context) string {
	if s.configClient != nil {
		return s.configClient.FetchMemorySummaryPrompt(ctx)
	}
	return config.DefaultConsolidateMemoryPrompt
}

func filterConversationMessages(messages []openai.ChatCompletionMessageParamUnion) []openai.ChatCompletionMessageParamUnion {
	var filtered []openai.ChatCompletionMessageParamUnion

	for _, msg := range messages {
		if msg.OfSystem != nil {
			continue
		}

		if msg.OfAssistant != nil {
			content := msg.OfAssistant.Content
			if content.OfString.Valid() {
				if strings.HasPrefix(content.OfString.Value, "[Vision]") {
					continue
				}
			}
		}

		filtered = append(filtered, msg)
	}

	return filtered
}

// formatMessagesAsText 已移至 parser.go，此处保留一个委托
// 删除此注释后，直接使用 parser.go 中的实现

// BuildSystemPrompt 构建包含记忆和时区的系统提示词
// 使用 ConfigKV 中的对话提示词模板，替换 $personality$ 和 $memory$ 占位符
func (s *MemoryService) BuildSystemPrompt(
	ctx context.Context,
	characterPersonality string, // 角色人设（来自 character.system_prompt）
	characterLanguage string, // 角色语言
	characterID, userID uuid.UUID,
	clientTimezone string,
) (string, error) {
	// 获取记忆
	memoryBank, err := s.memoryModel.Get(ctx, memory.GetFilters{
		CharacterID: characterID,
		UserID:      userID,
	})
	if err != nil {
		return "", fmt.Errorf("failed to get memory: %w", err)
	}

	// 准备记忆内容
	memoryContent := "No previous conversation history."
	if memoryBank != nil && memoryBank.SummaryMemories != "" {
		memoryContent = memoryBank.SummaryMemories
	}

	// 获取对话提示词模板
	promptTemplate := s.getDialogPromptTemplate(ctx)

	// 替换占位符
	vars := map[string]string{
		"personality":        characterPersonality,
		"memory":             memoryContent,
		"character_language": characterLanguage,
	}
	fullPrompt := ReplaceVariables(promptTemplate, vars)

	// 添加时区信息
	if clientTimezone != "" {
		fullPrompt += fmt.Sprintf("\n\n---\n# Current Time:\n%s", clientTimezone)
	}

	s.logger.DebugContext(ctx, "Built system prompt",
		slog.String("character_id", characterID.String()),
		slog.String("user_id", userID.String()),
		slog.Bool("has_memory", memoryBank != nil && memoryBank.SummaryMemories != ""),
		slog.Int("prompt_len", len(fullPrompt)))

	return fullPrompt, nil
}

// getDialogPromptTemplate 获取角色对话提示词模板
func (s *MemoryService) getDialogPromptTemplate(ctx context.Context) string {
	if s.configClient != nil {
		return s.configClient.FetchDialogPrompt(ctx)
	}
	return config.DefaultDialogSystemPrompt
}

func GetCurrentTimezone() string {
	return time.Now().Format("2006-01-02 15:04 MST")
}
