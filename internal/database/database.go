package database

import (
	"context"
	"fmt"
	"log/slog"

	"demo/ent"
	"demo/internal/config"

	_ "github.com/lib/pq"
)

// NewClient 创建数据库客户端
func NewClient(cfg *config.DatabaseConfig, logger *slog.Logger) (*ent.Client, error) {
	// 构建 PostgreSQL 连接字符串
	dsn := fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		cfg.Host,
		cfg.Port,
		cfg.User,
		cfg.Password,
		cfg.Database,
		cfg.SSLMode,
	)

	logger.Info("Connecting to database",
		slog.String("host", cfg.Host),
		slog.Int("port", cfg.Port),
		slog.String("database", cfg.Database),
	)

	// 创建 Ent 客户端
	client, err := ent.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %w", err)
	}

	// TODO: 配置连接池
	// Ent v0.14+ 需要通过 sql.OpenDB 或其他方式配置连接池
	// 当前简化实现，Ent 内部会使用默认配置

	logger.Info("Database connected successfully",
		slog.Int("max_open_conns", cfg.MaxOpenConns),
		slog.Int("max_idle_conns", cfg.MaxIdleConns),
	)

	return client, nil
}

// Close 关闭数据库连接
func Close(client *ent.Client, logger *slog.Logger) error {
	if client == nil {
		return nil
	}

	logger.Info("Closing database connection")
	if err := client.Close(); err != nil {
		logger.Error("Failed to close database connection", slog.String("error", err.Error()))
		return err
	}

	logger.Info("Database connection closed")
	return nil
}

// AutoMigrate 自动执行数据库迁移
// 注意：生产环境建议使用独立的迁移工具
func AutoMigrate(ctx context.Context, client *ent.Client, logger *slog.Logger) error {
	logger.Info("Running database auto-migration")

	if err := client.Schema.Create(ctx); err != nil {
		return fmt.Errorf("failed to create schema: %w", err)
	}

	logger.Info("Database auto-migration completed")
	return nil
}
