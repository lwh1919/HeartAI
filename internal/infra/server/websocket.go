package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"demo/internal/biz/usecase"
	"demo/internal/infra/ai"
	"demo/internal/infra/configkv"
	httphandler "demo/internal/interface/http"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// WebSocketServer WebSocket 服务器
type WebSocketServer struct {
	echo         *echo.Echo
	host         string
	port         int
	logger       *slog.Logger
	handler      *httphandler.WebSocketHandler // WebSocket 处理器（接口层）
	shutdownChan chan struct{}                 // 用于通知所有 WebSocket 连接优雅关闭
}

// WebSocketServerDeps 服务器依赖（DDD 架构：依赖 Usecase 层和 Client 层）
type WebSocketServerDeps struct {
	MemoryUsecase       *usecase.MemoryUsecase
	CharacterUsecase    *usecase.CharacterUsecase
	ConversationUsecase *usecase.ConversationUsecase // 统一的对话用例
	ConfigClient        *configkv.Client             // 配置客户端
	AIFactory           *ai.Factory                  // AI 客户端工厂
}

// NewWebSocketServer 创建服务器实例
func NewWebSocketServer(
	host string,
	port int,
	logger *slog.Logger,
	deps WebSocketServerDeps,
) *WebSocketServer {
	e := echo.New()

	// // 隐藏 Banner
	// e.HideBanner = true
	// e.HidePort = true

	// 配置中间件
	e.Use(middleware.RequestID())
	e.Use(middleware.Recover()) //无法捕获goroutine的panic
	e.Use(middleware.CORS())
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			start := time.Now()
			req := c.Request()
			err := next(c)
			duration := time.Since(start)
			status := c.Response().Status
			logger.Info("HTTP",
				slog.String("method", req.Method),
				slog.String("path", req.URL.Path),
				slog.Int("status", status),
				slog.String("duration", fmt.Sprintf("%.2fms", duration.Seconds()*1000)),
				slog.String("ip", c.RealIP()),
			)

			return err
		}
	})

	// 创建 WebSocket 处理器（接口层）
	handler := httphandler.NewWebSocketHandler(
		deps.ConversationUsecase,
		deps.AIFactory,
		logger,
	)

	return &WebSocketServer{
		echo:         e,
		host:         host,
		port:         port,
		logger:       logger,
		handler:      handler,
		shutdownChan: make(chan struct{}),
	}
}

// RegisterRoutes 注册路由
func (s *WebSocketServer) RegisterRoutes() {
	// 健康检查
	s.echo.GET("/health", s.handler.HandleHealth)
	// WebSocket 连接
	s.echo.GET("/ws/conversation", s.handler.HandleWebSocket)
}

// Echo 返回 Echo 实例（用于测试）
func (s *WebSocketServer) Echo() *echo.Echo {
	return s.echo
}

// Start 启动服务器
func (s *WebSocketServer) Start() error {
	addr := fmt.Sprintf("%s:%d", s.host, s.port)
	s.logger.Info("Starting HTTP server", slog.String("address", addr))
	if err := s.echo.Start(addr); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("failed to start server: %w", err)
	}
	s.logger.Info("HTTP server started successfully", slog.String("address", addr))
	return nil
}

// Shutdown 优雅关闭服务器
func (s *WebSocketServer) Shutdown(ctx context.Context) error {
	s.logger.Info("Shutting down HTTP server")

	// 通知所有 WebSocket 连接开始关闭
	// TODO(distributed): 分布式场景下，可以通过以下方式管理连接：
	// 1. Redis PubSub: 发布关闭事件到所有实例
	// 2. etcd Watch: 监听服务状态变化
	// 3. 服务网格: 使用 Istio/Linkerd 的优雅下线机制
	// 4. 连接注册表: 使用 Redis/etcd 存储活跃连接，支持跨实例查询
	close(s.shutdownChan)

	// 给连接一些时间完成清理
	time.Sleep(1 * time.Second)

	// 关闭 HTTP 服务器
	if err := s.echo.Shutdown(ctx); err != nil {
		return fmt.Errorf("failed to shutdown server: %w", err)
	}

	s.logger.Info("HTTP server stopped")
	return nil
}
