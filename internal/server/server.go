package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"demo/ent"
	"demo/internal/config"
	"demo/internal/websocket"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// Server HTTP 服务器
type Server struct {
	echo      *echo.Echo
	config    *config.ServerConfig
	logger    *slog.Logger
	wsManager *websocket.Manager
	db        *ent.Client
}

// NewServer 创建服务器实例
func NewServer(
	cfg *config.Config,
	logger *slog.Logger,
	wsManager *websocket.Manager,
	db *ent.Client,
) *Server {
	e := echo.New()

	// 隐藏 Banner
	e.HideBanner = true
	e.HidePort = true

	// 配置中间件
	e.Use(middleware.Recover())
	e.Use(middleware.CORS())
	e.Use(middleware.RequestID())

	// 自定义日志中间件
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			req := c.Request()
			res := c.Response()

			err := next(c)

			logger.Info("HTTP request",
				slog.String("method", req.Method),
				slog.String("path", req.URL.Path),
				slog.Int("status", res.Status),
				slog.String("remote_ip", c.RealIP()),
				slog.String("request_id", c.Response().Header().Get(echo.HeaderXRequestID)),
			)

			return err
		}
	})

	return &Server{
		echo:      e,
		config:    &cfg.Server,
		logger:    logger,
		wsManager: wsManager,
		db:        db,
	}
}

// RegisterRoutes 注册路由
func (s *Server) RegisterRoutes() {
	// 健康检查
	s.echo.GET("/health", s.handleHealth)

	// WebSocket 连接
	s.echo.GET("/ws/conversation", s.handleWebSocket)

	// TODO: 添加其他 HTTP API 路由
	// s.echo.GET("/api/characters", s.handleListCharacters)
	// s.echo.POST("/api/characters", s.handleCreateCharacter)
}

// Start 启动服务器
func (s *Server) Start() error {
	addr := fmt.Sprintf("%s:%d", s.config.Host, s.config.Port)

	s.logger.Info("Starting HTTP server",
		slog.String("address", addr),
	)

	if err := s.echo.Start(addr); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("failed to start server: %w", err)
	}

	return nil
}

// Shutdown 优雅关闭服务器
func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("Shutting down HTTP server")

	// 关闭所有 WebSocket 连接
	s.wsManager.CloseAll()

	// 关闭 HTTP 服务器
	if err := s.echo.Shutdown(ctx); err != nil {
		return fmt.Errorf("failed to shutdown server: %w", err)
	}

	s.logger.Info("HTTP server stopped")
	return nil
}
