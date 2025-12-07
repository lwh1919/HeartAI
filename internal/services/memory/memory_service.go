package memory

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"demo/internal/models/memory"
	"demo/internal/pipeline/interfaces"

	"github.com/google/uuid"
	"github.com/openai/openai-go"
)

type MemoryService struct {
	memoryModel *memory.MemoryModel
	logger      *slog.Logger
}

func NewMemoryService(memoryModel *memory.MemoryModel, logger *slog.Logger) *MemoryService {
	return &MemoryService{
		memoryModel: memoryModel,
		logger:      logger,
	}
}

// GenerateGreetingPrompt 生成打招呼提示词
func (s *MemoryService) GenerateGreetingPrompt(
	ctx context.Context,
	characterID, userID uuid.UUID,
	clientTimezone string,
) (string, error) {
	memoryBank, err := s.memoryModel.GetMemory(ctx, memory.GetMemoryParams{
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

	prompt := ReplaceVariables(PromptGreetingWithMemory, vars)

	s.logger.InfoContext(ctx, "Generated greeting prompt",
		slog.String("character_id", characterID.String()),
		slog.String("user_id", userID.String()),
		slog.Bool("has_memory", memoryBank != nil && memoryBank.SummaryLastRound != ""))

	return prompt, nil
}

// OnPipelineStop 在 Pipeline 停止时调用，进行记忆整合
func (s *MemoryService) OnPipelineStop(
	ctx context.Context,
	characterID, userID uuid.UUID,
	llmClient interfaces.LLMClient,
) error {
	s.logger.InfoContext(ctx, "Starting memory consolidation",
		slog.String("character_id", characterID.String()),
		slog.String("user_id", userID.String()))

	// 1. 获取现有记忆（可能为空）
	memoryBank, err := s.memoryModel.GetMemory(ctx, memory.GetMemoryParams{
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

	// 2. 获取对话历史
	allMessages := llmClient.GetMessages()
	conversationMessages := filterConversationMessages(allMessages)

	if len(conversationMessages) == 0 {
		s.logger.InfoContext(ctx, "No conversation messages to consolidate")
		return nil
	}

	// 3. 生成当前轮对话摘要
	lastRoundSummary, err := s.summarizeLastRound(ctx, llmClient, conversationMessages)
	if err != nil {
		s.logger.ErrorContext(ctx, "Failed to summarize last round", slog.String("error", err.Error()))
		lastRoundSummary = ""
	}

	// 4. 整合长期记忆
	var consolidatedMemory string
	if lastRoundSummary != "" && lastRoundSummary != "N/A" {
		consolidatedMemory, err = s.consolidateMemory(ctx, llmClient, existingMemory, conversationMessages)
		if err != nil {
			s.logger.ErrorContext(ctx, "Failed to consolidate memory", slog.String("error", err.Error()))
			consolidatedMemory = existingMemory
		}
	} else {
		consolidatedMemory = existingMemory
	}

	// 5. Upsert 记忆
	err = s.memoryModel.UpsertMemory(ctx, memory.UpsertMemoryParams{
		CharacterID:      characterID,
		UserID:           userID,
		Summary:          consolidatedMemory,
		LastRoundSummary: lastRoundSummary,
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

func (s *MemoryService) summarizeLastRound(
	ctx context.Context,
	llmClient interfaces.LLMClient,
	messages []openai.ChatCompletionMessageParamUnion,
) (string, error) {
	conversationText := formatMessagesAsText(messages)
	vars := map[string]string{"messages": conversationText}
	prompt := ReplaceVariables(PromptSummarizeLastRound, vars)

	responseChan := make(chan interfaces.LLMResponse, 10)
	go llmClient.SendMessage(openai.UserMessage(prompt), responseChan)

	var summary strings.Builder
	for resp := range responseChan {
		if resp.Error != nil {
			return "", fmt.Errorf("LLM error during summarization: %w", resp.Error)
		}
		summary.WriteString(resp.Message)
	}

	result := strings.TrimSpace(summary.String())
	s.logger.DebugContext(ctx, "Generated last round summary", slog.Int("summary_len", len(result)))

	return result, nil
}

func (s *MemoryService) consolidateMemory(
	ctx context.Context,
	llmClient interfaces.LLMClient,
	existingMemory string,
	messages []openai.ChatCompletionMessageParamUnion,
) (string, error) {
	conversationText := formatMessagesAsText(messages)
	vars := map[string]string{
		"memory":   existingMemory,
		"messages": conversationText,
	}
	prompt := ReplaceVariables(PromptConsolidateMemory, vars)

	responseChan := make(chan interfaces.LLMResponse, 10)
	go llmClient.SendMessage(openai.UserMessage(prompt), responseChan)

	var consolidated strings.Builder
	for resp := range responseChan {
		if resp.Error != nil {
			return "", fmt.Errorf("LLM error during consolidation: %w", resp.Error)
		}
		consolidated.WriteString(resp.Message)
	}

	result := strings.TrimSpace(consolidated.String())
	s.logger.DebugContext(ctx, "Consolidated memory",
		slog.Int("old_len", len(existingMemory)),
		slog.Int("new_len", len(result)))

	return result, nil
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

func formatMessagesAsText(messages []openai.ChatCompletionMessageParamUnion) string {
	var builder strings.Builder

	for _, msg := range messages {
		if msg.OfUser != nil {
			content := msg.OfUser.Content
			if content.OfString.Valid() {
				builder.WriteString(fmt.Sprintf("User: %s\n", content.OfString.Value))
			}
		} else if msg.OfAssistant != nil {
			content := msg.OfAssistant.Content
			if content.OfString.Valid() {
				builder.WriteString(fmt.Sprintf("Assistant: %s\n", content.OfString.Value))
			}
		}
	}

	return strings.TrimSpace(builder.String())
}

// BuildSystemPrompt 构建包含记忆和时区的系统提示词
func (s *MemoryService) BuildSystemPrompt(
	ctx context.Context,
	basePrompt string,
	characterID, userID uuid.UUID,
	clientTimezone string,
) (string, error) {
	memoryBank, err := s.memoryModel.GetMemory(ctx, memory.GetMemoryParams{
		CharacterID: characterID,
		UserID:      userID,
	})
	if err != nil {
		return "", fmt.Errorf("failed to get memory: %w", err)
	}

	memorySection := ""
	if memoryBank != nil && memoryBank.SummaryMemories != "" {
		memorySection = fmt.Sprintf("\n\n## Memory Context:\n%s", memoryBank.SummaryMemories)
	}

	timezoneSection := ""
	if clientTimezone != "" {
		timezoneSection = fmt.Sprintf("\n\n## Current Time:\n%s", clientTimezone)
	}

	fullPrompt := basePrompt + memorySection + timezoneSection

	s.logger.DebugContext(ctx, "Built system prompt",
		slog.String("character_id", characterID.String()),
		slog.String("user_id", userID.String()),
		slog.Bool("has_memory", memoryBank != nil && memoryBank.SummaryMemories != ""),
		slog.Int("prompt_len", len(fullPrompt)))

	return fullPrompt, nil
}

func GetCurrentTimezone() string {
	return time.Now().Format("2006-01-02 15:04 MST")
}
