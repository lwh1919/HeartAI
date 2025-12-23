package database

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"demo/internal/data/ent"
	"demo/pkg/config"

	_ "github.com/lib/pq"
)

// NewClientFromEnv 从环境变量创建数据库客户端
func NewClientFromEnv(logger *slog.Logger) (*ent.Client, error) {
	// 从环境变量读取配置
	host := config.GetEnv("DB_HOST", "localhost")
	port := config.GetEnvInt("DB_PORT", 5432)
	user := config.GetEnv("DB_USER", "postgres")
	password := config.GetEnv("DB_PASSWORD", "password")
	database := config.GetEnv("DB_NAME", "demo")
	sslmode := config.GetEnv("DB_SSLMODE", "disable")

	// 构建连接字符串
	dsn := fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		host, port, user, password, database, sslmode,
	)

	logger.Info("Connecting to database",
		slog.String("host", host),
		slog.Int("port", port),
		slog.String("database", database),
	)

	// 创建 Ent 客户端
	client, err := ent.Open("postgres", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database connection: %w", err)
	}

	// 可选：启用 debug 模式
	if os.Getenv("LOG_LEVEL") == "debug" {
		client = client.Debug()
	}

	logger.Info("Database connected successfully")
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

//TODO 版本化迁移

// AutoMigrate 自动执行数据库迁移
func AutoMigrate(ctx context.Context, client *ent.Client, logger *slog.Logger) error {
	logger.Info("Running database auto-migration")

	if err := client.Schema.Create(ctx); err != nil {
		return fmt.Errorf("failed to create schema: %w", err)
	}

	logger.Info("Database auto-migration completed")
	return nil
}
