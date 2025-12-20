package service

import "context"

// ConfigClient 配置客户端接口（外部服务）
// 职责：提供动态配置访问（通用 KV 能力）
// 注意：这不是 Repository（不负责领域对象持久化），是外部服务接口
type ConfigClient interface {
	// Fetch 获取配置值，如果不存在返回空字符串
	Fetch(ctx context.Context, key string) (string, error)

	// FetchWithDefault 获取配置值，如果不存在返回默认值
	FetchWithDefault(ctx context.Context, key string, defaultValue string) string
}
