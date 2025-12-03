package main

import (
	"context"
	"fmt"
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
	// 1. 加载 .env 文件
	if err := config.LoadEnvFile(".env"); err != nil {
		log.Printf("Warning: Failed to load .env file: %v", err)
	}

	// 2. 初始化日志
	logLevel := config.GetEnv("LOG_LEVEL", "info")
	logFormat := config.GetEnv("LOG_FORMAT", "json")

	appLogger, err := logger.NewLoggerFromEnv(logLevel, logFormat)
	if err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}

	appLogger.Info("Starting demo application")

	// 3. 连接数据库
	db, err := database.NewClientFromEnv(appLogger)
	if err != nil {
		appLogger.Error("Failed to connect to database", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer func() {
		if err := database.Close(db, appLogger); err != nil {
			appLogger.Error("Failed to close database", slog.String("error", err.Error()))
		}
	}()

	// 4. 自动迁移数据库（开发环境）
	if err := database.AutoMigrate(context.Background(), db, appLogger); err != nil {
		appLogger.Warn("Database auto-migration failed", slog.String("error", err.Error()))
	}

	// 5. 创建 WebSocket 管理器
	wsManager := websocket.NewManager(appLogger)

	// 6. 创建 HTTP 服务器
	serverHost := config.GetEnv("SERVER_HOST", "0.0.0.0")
	serverPort := config.GetEnvInt("SERVER_PORT", 8080)

	srv := server.NewServer(serverHost, serverPort, appLogger, wsManager, db)
	srv.RegisterRoutes()

	// 7. 启动服务器
	go func() {
		if err := srv.Start(); err != nil {
			appLogger.Error("Server failed to start", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	appLogger.Info("Server started successfully",
		slog.String("address", fmt.Sprintf("%s:%d", serverHost, serverPort)),
	)

	// 8. 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	appLogger.Info("Shutting down server...")

	// 9. 优雅关闭
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		appLogger.Error("Server forced to shutdown", slog.String("error", err.Error()))
	}

	appLogger.Info("Server stopped gracefully")
}
