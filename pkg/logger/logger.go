package logger

import (
	"fmt"
	"log/slog"
	"os"
)

// NewLoggerFromEnv 从环境变量创建日志记录器
func NewLoggerFromEnv(logLevel, logFormat string) (*slog.Logger, error) {
	// 解析日志级别
	var level slog.Level
	switch logLevel {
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
		Level:     level,
		AddSource: true,
	}

	// 根据格式选择 handler
	var handler slog.Handler
	switch logFormat {
	case "json":
		handler = slog.NewJSONHandler(os.Stdout, opts)
	case "text":
		handler = slog.NewTextHandler(os.Stdout, opts)
	default:
		return nil, fmt.Errorf("unsupported log format: %s", logFormat)
	}

	logger := slog.New(handler)

	logger.Info("Logger initialized",
		slog.String("level", logLevel),
		slog.String("format", logFormat),
	)

	return logger, nil
}
