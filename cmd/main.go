package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"demo/internal/config"
	"demo/internal/configkv"
	"demo/internal/database"
	grpcserver "demo/internal/grpc"
	authservice "demo/internal/grpc/services/auth"
	characterservice "demo/internal/grpc/services/character"
	configkvservice "demo/internal/grpc/services/configkv"
	"demo/internal/models/characters"
	configkvmodel "demo/internal/models/configkv"
	memorymodel "demo/internal/models/memory"
	usermodel "demo/internal/models/user"
	"demo/internal/server"
	"demo/internal/services/character"
	"demo/internal/services/memory"
	"demo/pkg/jwt"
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
	// 注意：不使用 defer，在函数末尾手动关闭（确保在服务器关闭后）

	// 4. 自动迁移
	if err := database.AutoMigrate(context.Background(), db, appLogger); err != nil {
		return fmt.Errorf("auto migrate database: %w", err)
	}

	// 4.5 预注入配置数据
	if err := database.SeedConfigKV(context.Background(), db, appLogger); err != nil {
		appLogger.Warn("Failed to seed config", slog.String("error", err.Error()))
		// 不阻止启动，只是警告
	}

	// 5. 创建依赖（分层：Model → Client → Service）
	// Model 层（数据访问）
	characterModel := characters.NewCharacterModel(db)
	memoryModel := memorymodel.NewMemoryModel(db, appLogger)
	configKVModel := configkvmodel.NewConfigKVModel(db, appLogger)
	userModel := usermodel.NewUserModel(db, appLogger)

	// Client 层（配置管理）
	configClient := configkv.NewClient(configKVModel, appLogger)
	jwtClient := jwt.NewClient()

	// Service 层（业务逻辑）
	characterSvc := character.NewCharacterService(characterModel, appLogger)
	memorySvc := memory.NewMemoryService(memoryModel, appLogger)
	memorySvc.SetConfigClient(configClient) // 注入配置客户端

	// 6. 创建 WebSocket 服务器（原有的 HTTP Server）
	serverHost := config.GetEnv("SERVER_HOST", "0.0.0.0")
	serverPort := config.GetEnvInt("SERVER_PORT", 8080)
	srv := server.NewServer(serverHost, serverPort, appLogger, server.ServerDeps{
		CharacterService: characterSvc,
		MemoryService:    memorySvc,
		ConfigClient:     configClient,
	})
	srv.RegisterRoutes()

	// 7. 创建 gRPC 服务
	grpcPort := config.GetEnvInt("GRPC_PORT", 9090)
	grpcSrv := grpcserver.NewServer(grpcserver.ServerParams{
		GRPCPort:  grpcPort,
		JWTClient: jwtClient,
		AuthService: authservice.NewAuthService(
			userModel,
			jwtClient,
			appLogger,
		),
		CharacterService: characterservice.NewCharacterService(
			characterModel,
			memoryModel,
			appLogger,
		),
		ConfigKVService: configkvservice.NewConfigKVService(
			configKVModel,
			appLogger,
		),
		Logger: appLogger,
	})

	// 8. 创建 HTTP Gateway
	gatewayPort := config.GetEnvInt("GATEWAY_PORT", 8081)
	gateway, err := grpcserver.NewGateway(context.Background(), grpcPort, appLogger)
	if err != nil {
		return fmt.Errorf("create gateway: %w", err)
	}

	// 9. 启动所有服务器（非阻塞，带错误检测）
	errChan := make(chan error, 3)

	// WebSocket Server
	go func() {
		appLogger.Info("Starting WebSocket server", slog.Int("port", serverPort))
		if err := srv.Start(); err != nil {
			errChan <- fmt.Errorf("websocket server: %w", err)
		}
	}()

	// gRPC Server
	go func() {
		appLogger.Info("Starting gRPC server", slog.Int("port", grpcPort))
		if err := grpcSrv.Start(); err != nil {
			errChan <- fmt.Errorf("grpc server: %w", err)
		}
	}()

	// Gateway Server
	gatewayAddr := fmt.Sprintf(":%d", gatewayPort)
	gatewayServer := &http.Server{
		Addr:    gatewayAddr,
		Handler: gateway,
	}
	go func() {
		appLogger.Info("Starting HTTP Gateway", slog.String("address", gatewayAddr))
		if err := gatewayServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errChan <- fmt.Errorf("gateway server: %w", err)
		}
	}()

	// 等待服务器启动或失败（100ms 内应该能发现端口冲突等问题）
	select {
	case err := <-errChan:
		return fmt.Errorf("server failed to start: %w", err)
	case <-time.After(100 * time.Millisecond):
		appLogger.Info("All servers started successfully",
			slog.String("ws_host", serverHost),
			slog.Int("ws_port", serverPort),
			slog.Int("grpc_port", grpcPort),
			slog.Int("gateway_port", gatewayPort))
	}

	// 10. 等待信号 & 优雅关闭
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	appLogger.Info("Shutting down servers...")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// 关闭所有服务器（按依赖顺序）
	// 1. 停止 Gateway（不再接受新的 HTTP 请求）
	if err := gatewayServer.Shutdown(ctx); err != nil {
		appLogger.Error("Gateway shutdown error", slog.String("error", err.Error()))
	}

	// 2. 停止 gRPC 服务器（不再接受新的 gRPC 请求）
	grpcSrv.Stop()

	// 3. 停止 WebSocket 服务器（等待所有连接关闭）
	if err := srv.Shutdown(ctx); err != nil {
		appLogger.Error("WebSocket shutdown error", slog.String("error", err.Error()))
	}

	// 4. 最后关闭数据库（确保所有请求都已处理完）
	if err := database.Close(db, appLogger); err != nil {
		appLogger.Error("Failed to close database", slog.String("error", err.Error()))
	}

	return nil
}
