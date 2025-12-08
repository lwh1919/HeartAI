package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"demo/internal/configkv"
	"demo/internal/services/character"
	"demo/internal/services/memory"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// Server HTTP 服务器
type Server struct {
	echo         *echo.Echo
	host         string
	port         int
	logger       *slog.Logger
	deps         ServerDeps
	shutdownChan chan struct{} // 用于通知所有 WebSocket 连接优雅关闭
}

// ServerDeps 服务器依赖（只依赖 Service 层和 Client 层）
type ServerDeps struct {
	CharacterService *character.CharacterService
	MemoryService    *memory.MemoryService
	ConfigClient     *configkv.Client // 配置客户端
}

// NewServer 创建服务器实例
func NewServer(
	host string,
	port int,
	logger *slog.Logger,
	deps ServerDeps,
) *Server {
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

	return &Server{
		echo:         e,
		host:         host,
		port:         port,
		logger:       logger,
		deps:         deps, //依赖注入
		shutdownChan: make(chan struct{}),
	}
}

// RegisterRoutes 注册路由
func (s *Server) RegisterRoutes() {
	// 健康检查
	s.echo.GET("/health", s.handleHealth)
	// WebSocket 连接
	s.echo.GET("/ws/conversation", s.handleWebSocket)
}

// Echo 返回 Echo 实例（用于测试）
func (s *Server) Echo() *echo.Echo {
	return s.echo
}

// Start 启动服务器
func (s *Server) Start() error {
	addr := fmt.Sprintf("%s:%d", s.host, s.port)
	s.logger.Info("Starting HTTP server", slog.String("address", addr))
	if err := s.echo.Start(addr); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("failed to start server: %w", err)
	}
	s.logger.Info("HTTP server started successfully", slog.String("address", addr))
	return nil
}

// Shutdown 优雅关闭服务器
func (s *Server) Shutdown(ctx context.Context) error {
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
