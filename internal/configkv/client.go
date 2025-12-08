package configkv

import (
	"context"
	"log/slog"

	"demo/internal/config"
	configkvmodel "demo/internal/models/configkv"
)

// Client 配置 KV 客户端
// 提供便捷的配置获取方法，支持默认值回退
type Client struct {
	model  *configkvmodel.ConfigKVModel
	logger *slog.Logger
}

// NewClient 创建配置客户端
func NewClient(model *configkvmodel.ConfigKVModel, logger *slog.Logger) *Client {
	return &Client{
		model:  model,
		logger: logger,
	}
}

// Fetch 获取配置值，如果不存在返回空字符串
func (c *Client) Fetch(ctx context.Context, key ConfigKey) (string, error) {
	kv, err := c.model.GetByKey(ctx, string(key))
	if err != nil {
		return "", err
	}
	if kv == nil {
		return "", nil
	}
	return kv.Value, nil
}

// FetchWithDefault 获取配置值，如果不存在返回默认值
func (c *Client) FetchWithDefault(ctx context.Context, key ConfigKey, defaultValue string) string {
	value, err := c.Fetch(ctx, key)
	if err != nil {
		c.logger.WarnContext(ctx, "Failed to fetch config",
			slog.String("key", string(key)),
			slog.String("error", err.Error()))
		return defaultValue
	}
	if value == "" {
		return defaultValue
	}
	return value
}

// ========================================
// 便捷方法：提示词配置
// ========================================

// FetchGreetingPrompt 获取打招呼提示词
func (c *Client) FetchGreetingPrompt(ctx context.Context) string {
	return c.FetchWithDefault(ctx, GreetingPromptKey, config.DefaultGreetingPrompt)
}

// FetchDialogPrompt 获取角色对话系统提示词
func (c *Client) FetchDialogPrompt(ctx context.Context) string {
	return c.FetchWithDefault(ctx, DialogPromptKey, config.DefaultDialogSystemPrompt)
}

// FetchVLMPrompt 获取 VLM 分析提示词
func (c *Client) FetchVLMPrompt(ctx context.Context) string {
	return c.FetchWithDefault(ctx, VLMPromptKey, config.DefaultVLMPrompt)
}

// FetchASRPrompt 获取 ASR 提示词
func (c *Client) FetchASRPrompt(ctx context.Context) string {
	return c.FetchWithDefault(ctx, ASRPromptKey, config.DefaultASRPrompt)
}

// FetchMemorySummaryPrompt 获取记忆整合提示词
func (c *Client) FetchMemorySummaryPrompt(ctx context.Context) string {
	return c.FetchWithDefault(ctx, MemorySummaryPromptKey, config.DefaultConsolidateMemoryPrompt)
}

// FetchMemoryLastRoundPrompt 获取最近一轮摘要提示词
func (c *Client) FetchMemoryLastRoundPrompt(ctx context.Context) string {
	return c.FetchWithDefault(ctx, MemoryLastRoundPromptKey, config.DefaultSummarizeLastRoundPrompt)
}

// ========================================
// 便捷方法：Provider 配置
// ========================================

// FetchMemoryProvider 获取记忆摘要 Provider ID
func (c *Client) FetchMemoryProvider(ctx context.Context) (string, error) {
	return c.Fetch(ctx, MemoryProviderKey)
}

// FetchVLMProvider 获取 VLM Provider ID
func (c *Client) FetchVLMProvider(ctx context.Context) (string, error) {
	return c.Fetch(ctx, VLMProviderKey)
}

// ========================================
// 管理方法
// ========================================

// Set 设置配置值（创建或更新）
func (c *Client) Set(ctx context.Context, key ConfigKey, value, description string) error {
	_, err := c.model.Upsert(ctx, configkvmodel.CreateParams{
		Key:         string(key),
		Value:       value,
		Description: description,
	})
	return err
}

// Delete 删除配置
func (c *Client) Delete(ctx context.Context, key ConfigKey) error {
	return c.model.Delete(ctx, string(key))
}

