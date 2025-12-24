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

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/biz/ports"
	"demo/internal/biz/usecase"
	"demo/internal/data"
	"demo/internal/infra/ai"
	"demo/internal/infra/ai/asr"
	asrmock "demo/internal/infra/ai/asr/mock"
	asrqwen "demo/internal/infra/ai/asr/qwen"
	"demo/internal/infra/ai/llm"
	llmdeepseek "demo/internal/infra/ai/llm/deepseek"
	mockllm "demo/internal/infra/ai/llm/mock"
	"demo/internal/infra/ai/tts"
	doubao "demo/internal/infra/ai/tts/doubao"
	mocktts "demo/internal/infra/ai/tts/mock"
	"demo/internal/infra/ai/vlm"
	mockvlm "demo/internal/infra/ai/vlm/mock"
	vlmqwen "demo/internal/infra/ai/vlm/qwen"
	"demo/internal/infra/configkv"
	infraConversation "demo/internal/infra/conversation"
	"demo/internal/infra/database"
	"demo/internal/infra/jwt"
	server "demo/internal/infra/server"
	a2achat "demo/internal/interface/grpc/service/a2a_chat"
	authservice "demo/internal/interface/grpc/service/auth"
	characterservice "demo/internal/interface/grpc/service/character"
	configkvservice "demo/internal/interface/grpc/service/configkv"
	"demo/pkg/config"
	"demo/pkg/logger"
	"demo/pkg/storage"

	"github.com/google/uuid"
	"github.com/labstack/gommon/log"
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

	// 5. 创建依赖（DDD 分层：Data → Biz → Service）

	// ========== Data 层（Repository 实现 + 数据访问）==========
	dataClient := data.NewData(db, appLogger)
	memoryRepo := data.NewMemoryRepository(dataClient)
	characterRepo := data.NewCharacterRepository(dataClient)
	userRepo := data.NewUserRepository(dataClient)

	// 数据访问层（技术表）
	configKVData := data.NewConfigKVData(dataClient)

	// ========== Infra 层（技术服务）==========
	// Client 层（配置管理）
	configClient := configkv.NewClient(configKVData, appLogger)
	jwtClient := jwt.NewClient()

	// STS Client（用于前端上传凭证）
	stsClient, err := storage.NewSTSClient(appLogger)
	if err != nil {
		appLogger.Warn("Failed to create STS client (COS upload will not work)",
			slog.String("error", err.Error()))
		// 不阻止启动，只是警告（开发环境可能没有配置 COS）
	}

	// ========== Infra 层（技术组件）==========
	asrRegistry := setupASRRegistry(appLogger)
	llmRegistry := setupLLMRegistry(appLogger)
	vlmRegistry := setupVLMRegistry(appLogger)
	ttsRegistry := setupTTSRegistry(appLogger)
	aiClientFactory := ai.NewFactory(ai.FactoryParams{
		Logger:      appLogger,
		ASRRegistry: asrRegistry,
		LLMRegistry: llmRegistry,
		VLMRegistry: vlmRegistry,
		TTSRegistry: ttsRegistry,
	})

	// ========== Biz 层（DDD 应用服务 Usecase）==========
	memoryUsecase := usecase.NewMemory(
		memoryRepo,
		aiClientFactory, // 实现 ports.LLMClientFactory 接口
		configClient,
		appLogger,
	)

	characterUsecase := usecase.NewCharacter(
		characterRepo,
		memoryRepo, // 注入 Repository 而非 Usecase
		appLogger,
	)

	// 创建 AuthUsecase（应用层：认证流程编排）
	authUsecase := usecase.NewAuth(
		userRepo,
		jwtClient,
		appLogger,
	)

	// Runtime工厂函数（根据characterID创建Runtime）⭐
	runtimeFactory := func(characterID uuid.UUID) (ports.ConversationRuntime, error) {
		// 1. 加载角色配置（获取AIConfig）
		char, err := characterUsecase.GetByID(context.Background(), characterID)
		if err != nil {
			return nil, err
		}

		// 2. 创建RuntimeImpl
		return infraConversation.NewRuntimeImpl(
			context.Background(),
			infraConversation.AIConfigParams{
				EarConfig:   char.AIConfig().Ear(),
				BrainConfig: char.AIConfig().Brain(),
				VoiceConfig: char.AIConfig().Voice(),
				EyeConfig:   char.AIConfig().Eye(),
			},
			aiClientFactory,
			appLogger,
		)
	}

	conversationUsecase := usecase.NewConversation(
		characterUsecase,
		memoryUsecase,
		runtimeFactory, // ⭐ 注入 Runtime 工厂
		configClient,
		appLogger,
	)

	// 6. 创建 WebSocket 服务器（使用新的 DDD Usecase）
	serverHost := config.GetEnv("SERVER_HOST", "0.0.0.0")
	serverPort := config.GetEnvInt("SERVER_PORT", 8080)
	srv := server.NewWebSocketServer(serverHost, serverPort, appLogger, server.ServerDeps{
		MemoryUsecase:       memoryUsecase,
		CharacterUsecase:    characterUsecase,
		ConversationUsecase: conversationUsecase,
		ConfigClient:        configClient,
		// ❌ 移除 AIFactory 字段（接口层不再需要）
	})
	srv.RegisterRoutes()

	// 7. 创建 gRPC 服务（使用新的 DDD 架构）
	grpcPort := config.GetEnvInt("GRPC_PORT", 9090)
	grpcSrv := server.NewGRPCServer(server.GRPCServerParams{
		GRPCPort:  grpcPort,
		JWTClient: jwtClient,
		Logger:    appLogger,
	})
	// 8. 创建业务服务实例（接口层）
	authSvc := authservice.NewAuthService(
		authUsecase, // 修改：从 userUsecase 改为 authUsecase
		stsClient,   // 注入 STS 客户端
		appLogger,
	)
	characterSvc := characterservice.NewCharacterService(
		characterUsecase,
		appLogger,
	)
	configKVSvc := configkvservice.NewConfigKVService(
		configKVData,
		appLogger,
	)
	a2aSvc, err := a2achat.NewService(appLogger)
	if err != nil {
		log.Warn("Failed to create a2achat service")
	}

	// 9. 注册服务到 gRPC Server（组装层职责 - Composition Root）
	grpcServer := grpcSrv.GetGRPCServer()
	demov1.RegisterAuthServiceServer(grpcServer, authSvc)
	demov1.RegisterCharacterServiceServer(grpcServer, characterSvc)
	demov1.RegisterConfigKVServiceServer(grpcServer, configKVSvc)
	demov1.RegisterA2AServiceServer(grpcServer, a2aSvc)

	// 8. 创建 HTTP Gateway
	gatewayPort := config.GetEnvInt("GATEWAY_PORT", 8081)
	gateway, err := server.NewGateway(context.Background(), grpcPort, appLogger)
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

// setupASRRegistry 初始化 ASR 注册表
func setupASRRegistry(logger *slog.Logger) *asr.Registry {
	registry := asr.NewRegistry()

	// 注册所有 Provider
	asrmock.RegisterTo(registry)
	asrqwen.RegisterTo(registry)

	return registry
}

func setupLLMRegistry(logger *slog.Logger) *llm.Registry {
	registry := llm.NewRegistry()

	// 注册所有 Provider
	llmdeepseek.RegisterTo(registry)
	mockllm.RegisterTo(registry)

	return registry
}

func setupVLMRegistry(logger *slog.Logger) *vlm.Registry {
	registry := vlm.NewRegistry()

	// 注册所有 Provider
	vlmqwen.RegisterTo(registry)
	mockvlm.RegisterTo(registry)

	return registry
}

func setupTTSRegistry(logger *slog.Logger) *tts.Registry {
	registry := tts.NewRegistry()

	// 注册所有 Provider
	doubao.RegisterTo(registry)
	mocktts.RegisterTo(registry)

	return registry
}
