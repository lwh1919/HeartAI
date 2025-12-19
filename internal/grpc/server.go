package grpc

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/grpc/interceptors"
	authservice "demo/internal/grpc/services/auth"
	characterservice "demo/internal/grpc/services/character"
	configkvservice "demo/internal/grpc/services/configkv"
	"demo/pkg/jwt"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/reflection"
	"google.golang.org/protobuf/encoding/protojson"
)

// Server gRPC 服务器
type Server struct {
	grpcServer *grpc.Server
	grpcPort   int
	logger     *slog.Logger

	// Services
	authService      *authservice.AuthService
	characterService *characterservice.CharacterService
	configKVService  *configkvservice.ConfigKVService
}

// ServerParams 服务器参数
type ServerParams struct {
	GRPCPort         int
	JWTClient        *jwt.Client
	AuthService      *authservice.AuthService
	CharacterService *characterservice.CharacterService
	ConfigKVService  *configkvservice.ConfigKVService
	Logger           *slog.Logger
}

// NewServer 创建 gRPC 服务器
func NewServer(params ServerParams) *Server {
	// 创建 gRPC Server 带拦截器（顺序：Recovery -> Auth -> Logging）
	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptors.NewRecoveryInterceptor(params.Logger),
			interceptors.NewAuthInterceptor(params.JWTClient, params.Logger),
			interceptors.NewLoggingInterceptor(params.Logger),
		),
	)

	// 注册服务
	demov1.RegisterAuthServiceServer(grpcServer, params.AuthService)
	demov1.RegisterCharacterServiceServer(grpcServer, params.CharacterService)
	demov1.RegisterConfigKVServiceServer(grpcServer, params.ConfigKVService)

	// 注册 reflection（用于调试）
	reflection.Register(grpcServer)

	return &Server{
		grpcServer:       grpcServer,
		grpcPort:         params.GRPCPort,
		logger:           params.Logger,
		authService:      params.AuthService,
		characterService: params.CharacterService,
		configKVService:  params.ConfigKVService,
	}
}

// Start 启动 gRPC 服务器
func (s *Server) Start() error {
	addr := fmt.Sprintf(":%d", s.grpcPort)
	lis, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	s.logger.Info("Starting gRPC server",
		slog.String("address", addr))

	return s.grpcServer.Serve(lis)
}

// Stop 停止 gRPC 服务器
func (s *Server) Stop() {
	s.logger.Info("Stopping gRPC server")
	s.grpcServer.GracefulStop()
}

// NewGateway 创建 HTTP Gateway
func NewGateway(ctx context.Context, grpcPort int, logger *slog.Logger) (http.Handler, error) {
	// 创建 gRPC 客户端连接
	grpcAddr := fmt.Sprintf("localhost:%d", grpcPort)
	conn, err := grpc.NewClient(
		grpcAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to gRPC server: %w", err)
	}

	// 配置 JSON marshaler 使用 proto 原始字段名（snake_case）
	jsonMarshaler := &runtime.JSONPb{
		MarshalOptions: protojson.MarshalOptions{
			UseProtoNames:   true, // 使用 proto 定义的字段名（snake_case）
			EmitUnpopulated: true, // 输出空字段（避免前端 undefined）
		},
		UnmarshalOptions: protojson.UnmarshalOptions{
			DiscardUnknown: true, // 忽略未知字段
		},
	}

	// 创建 Gateway Mux
	mux := runtime.NewServeMux(
		// 使用自定义 JSON marshaler
		runtime.WithMarshalerOption(runtime.MIMEWildcard, jsonMarshaler),
		// 自定义错误处理
		runtime.WithErrorHandler(func(ctx context.Context, mux *runtime.ServeMux, marshaler runtime.Marshaler, w http.ResponseWriter, r *http.Request, err error) {
			logger.ErrorContext(ctx, "Gateway error",
				slog.String("path", r.URL.Path),
				slog.String("error", err.Error()))
			runtime.DefaultHTTPErrorHandler(ctx, mux, marshaler, w, r, err)
		}),
		// 转发 Authorization header
		runtime.WithIncomingHeaderMatcher(func(key string) (string, bool) {
			switch key {
			case "Authorization", "authorization":
				return "authorization", true
			default:
				return runtime.DefaultHeaderMatcher(key)
			}
		}),
	)

	// 注册 Gateway handlers
	if err := demov1.RegisterAuthServiceHandler(ctx, mux, conn); err != nil {
		return nil, fmt.Errorf("failed to register auth gateway: %w", err)
	}
	if err := demov1.RegisterCharacterServiceHandler(ctx, mux, conn); err != nil {
		return nil, fmt.Errorf("failed to register character gateway: %w", err)
	}
	if err := demov1.RegisterConfigKVServiceHandler(ctx, mux, conn); err != nil {
		return nil, fmt.Errorf("failed to register configkv gateway: %w", err)
	}

	logger.Info("Gateway handlers registered",
		slog.String("grpc_address", grpcAddr))

	// 包装 CORS 中间件
	return CORSMiddleware(mux), nil
}
