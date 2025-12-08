package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"demo/internal/config"
	"demo/internal/configkv"
	"demo/internal/database"
	"demo/internal/models/characters"
	configkvmodel "demo/internal/models/configkv"
	memorymodel "demo/internal/models/memory"
	"demo/internal/server"
	"demo/internal/services/character"
	"demo/internal/services/memory"
	"demo/pkg/logger"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

// ---------- 主流程 ----------
func run() error {
	// 1. 加载 .env
	if err := config.LoadEnvFile(".env"); err != nil {
		return fmt.Errorf("load .env file: %w", err)
	}

	// 2. 初始化日志
	logLevel := config.GetEnv("LOG_LEVEL", "info")
	logFormat := config.GetEnv("LOG_FORMAT", "json")
	appLogger, err := logger.NewLoggerFromEnv(logLevel, logFormat)
	if err != nil {
		return fmt.Errorf("init logger: %w", err)
	}

	// 3. 连接数据库
	db, err := database.NewClientFromEnv(appLogger)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer func() {
		if err := database.Close(db, appLogger); err != nil {
			appLogger.Error("failed to close database", slog.String("error", err.Error()))
		}
	}()

	// 4. 自动迁移
	if err := database.AutoMigrate(context.Background(), db, appLogger); err != nil {
		return fmt.Errorf("auto migrate database: %w", err)
	}

	// 5. 创建依赖（分层：Model → Client → Service）
	// Model 层（数据访问）
	characterModel := characters.NewCharacterModel(db)
	memoryModel := memorymodel.NewMemoryModel(db, appLogger)
	configKVModel := configkvmodel.NewConfigKVModel(db, appLogger)

	// Client 层（配置管理）
	configClient := configkv.NewClient(configKVModel, appLogger)

	// Service 层（业务逻辑）
	characterService := character.NewCharacterService(characterModel, appLogger)
	memoryService := memory.NewMemoryService(memoryModel, appLogger)
	memoryService.SetConfigClient(configClient) // 注入配置客户端

	// 6. 创建并注册路由（注入 Service 层依赖）
	serverHost := config.GetEnv("SERVER_HOST", "0.0.0.0")
	serverPort := config.GetEnvInt("SERVER_PORT", 8080)
	srv := server.NewServer(serverHost, serverPort, appLogger, server.ServerDeps{
		CharacterService: characterService,
		MemoryService:    memoryService,
		ConfigClient:     configClient,
	})
	srv.RegisterRoutes()

	// 7. 启动服务器（非阻塞）
	go func() {
		if err := srv.Start(); err != nil {
			appLogger.Error("server failed to start", slog.String("error", err.Error()))
		}
	}()

	appLogger.Info("Server started",
		slog.String("host", serverHost),
		slog.Int("port", serverPort))

	// 8. 等待信号 & 优雅关闭
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	appLogger.Info("Shutting down server...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}
