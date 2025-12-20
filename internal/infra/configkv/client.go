package configkv

import (
	"context"
	"log/slog"

	"demo/internal/data"
)

// Client 配置 KV 客户端
// 提供便捷的配置获取方法，支持默认值回退
type Client struct {
	data   *data.ConfigKVData
	logger *slog.Logger
}

// NewClient 创建配置客户端
func NewClient(configData *data.ConfigKVData, logger *slog.Logger) *Client {
	return &Client{
		data:   configData,
		logger: logger,
	}
}

// Fetch 获取配置值，如果不存在返回空字符串
func (c *Client) Fetch(ctx context.Context, key string) (string, error) {
	kv, err := c.data.GetByKey(ctx, key)
	if err != nil {
		return "", err
	}
	if kv == nil {
		return "", nil
	}
	return kv.Value, nil
}

// FetchWithDefault 获取配置值，如果不存在返回默认值
func (c *Client) FetchWithDefault(ctx context.Context, key string, defaultValue string) string {
	value, err := c.Fetch(ctx, key)
	if err != nil {
		c.logger.WarnContext(ctx, "Failed to fetch config",
			slog.String("key", key),
			slog.String("error", err.Error()))
		return defaultValue
	}
	if value == "" {
		return defaultValue
	}
	return value
}

// ========================================
// 管理方法
// ========================================

// Set 设置配置值（创建或更新）
func (c *Client) Set(ctx context.Context, key string, value, description string) error {
	_, err := c.data.Upsert(ctx, data.CreateParams{
		Key:         key,
		Value:       value,
		Description: description,
	})
	return err
}

// Delete 删除配置
func (c *Client) Delete(ctx context.Context, key string) error {
	return c.data.Delete(ctx, key)
}
