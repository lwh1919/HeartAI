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

	// 5. 创建 HTTP 服务器
	serverHost := config.GetEnv("SERVER_HOST", "0.0.0.0")
	serverPort := config.GetEnvInt("SERVER_PORT", 8080)

	srv := server.NewServer(serverHost, serverPort, appLogger, db)
	srv.RegisterRoutes()

	// 6. 启动服务器
	go func() {
		if err := srv.Start(); err != nil {
			appLogger.Error("Server failed to start", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	appLogger.Info("Server started successfully",
		slog.String("address", fmt.Sprintf("%s:%d", serverHost, serverPort)),
	)

	// 7. 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	appLogger.Info("Shutting down server...")

	// 8. 优雅关闭
	// TODO(distributed): 分布式部署时的优雅关闭策略
	// 1. 服务摘除: 从负载均衡器/服务发现中移除实例
	//    - Kubernetes: 通过 PreStop hook 实现
	//    - Consul: 调用 agent/service/deregister
	//    - etcd: 删除服务注册的 key
	//
	// 2. 排空连接: 等待现有连接自然结束
	//    - 停止接受新连接
	//    - 给现有连接设置合理的超时时间（如 30s-60s）
	//    - 主动通知客户端重连到其他实例
	//
	// 3. 状态持久化: 保存必要的状态信息
	//    - 对话历史: 写入 Redis/DB
	//    - 用户会话: 保存到共享存储
	//    - 进行中的任务: 标记为可恢复状态
	//
	// 示例代码:
	//   // 1. 从服务发现中注销
	//   consulClient.Agent().ServiceDeregister(serviceID)
	//
	//   // 2. 停止接受新连接（设置健康检查失败）
	//   healthCheckFailed.Store(true)
	//
	//   // 3. 等待现有连接完成（带超时）
	//   ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	//   defer cancel()
	//   srv.Shutdown(ctx)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		appLogger.Error("Server forced to shutdown", slog.String("error", err.Error()))
	}

	appLogger.Info("Server stopped gracefully")
}
