package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"demo/internal/config"
	"demo/internal/database"
	"demo/internal/server"
	"demo/internal/websocket"
	"demo/pkg/logger"
)

func main() {
	// 1. 加载配置（不带热更新，用于初始化日志）
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	// 2. 初始化日志
	appLogger, err := logger.NewLogger(&cfg.Log)
	if err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}

	appLogger.Info("Starting demo application")

	// 3. 启用配置热更新
	cfg, err = config.LoadConfigWithHotReload(appLogger)
	if err != nil {
		appLogger.Error("Failed to enable config hot-reload", slog.String("error", err.Error()))
		os.Exit(1)
	}

	// 4. 连接数据库
	db, err := database.NewClient(&cfg.Database, appLogger)
	if err != nil {
		appLogger.Error("Failed to connect to database", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer func() {
		if err := database.Close(db, appLogger); err != nil {
			appLogger.Error("Failed to close database", slog.String("error", err.Error()))
		}
	}()

	// 5. 可选：自动迁移数据库（开发环境）
	// 生产环境建议使用独立的迁移工具
	if err := database.AutoMigrate(context.Background(), db, appLogger); err != nil {
		appLogger.Warn("Database auto-migration failed", slog.String("error", err.Error()))
		// 不退出，继续运行
	}

	// 6. 创建 WebSocket 管理器
	wsManager := websocket.NewManager(appLogger)

	// 7. 创建 HTTP 服务器
	srv := server.NewServer(cfg, appLogger, wsManager, db)
	srv.RegisterRoutes()

	// 8. 启动服务器（在 goroutine 中）
	go func() {
		if err := srv.Start(); err != nil {
			appLogger.Error("Server failed to start", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	appLogger.Info("Server started successfully",
		slog.String("host", cfg.Server.Host),
		slog.Int("port", cfg.Server.Port),
	)

	// 9. 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	appLogger.Info("Shutting down server...")

	// 10. 优雅关闭
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		appLogger.Error("Server forced to shutdown", slog.String("error", err.Error()))
	}

	appLogger.Info("Server stopped gracefully")
}
