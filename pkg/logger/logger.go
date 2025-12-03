package logger

import (
	"fmt"
	"log/slog"
	"os"

	"demo/internal/config"
)

// NewLogger 创建结构化日志记录器
func NewLogger(cfg *config.LogConfig) (*slog.Logger, error) {
	// 解析日志级别
	var level slog.Level
	switch cfg.Level {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	// 创建日志选项
	opts := &slog.HandlerOptions{
		Level: level,
		// 添加源代码位置信息
		AddSource: true,
	}

	// 根据配置选择输出格式
	var handler slog.Handler
	switch cfg.Format {
	case "json":
		handler = slog.NewJSONHandler(os.Stdout, opts)
	case "text":
		handler = slog.NewTextHandler(os.Stdout, opts)
	default:
		return nil, fmt.Errorf("unsupported log format: %s", cfg.Format)
	}

	// 创建 logger
	logger := slog.New(handler)

	logger.Info("Logger initialized",
		slog.String("level", cfg.Level),
		slog.String("format", cfg.Format),
	)

	return logger, nil
}
