package interceptors

import (
	"context"
	"log/slog"
	"strings"

	"demo/internal/infra/jwt"
	grpccontext "demo/internal/infra/server/context"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// TODO proto
// 不需要认证的方法白名单
var publicMethods = map[string]bool{
	"/demo.v1.AuthService/Login": true,
}

// NewAuthInterceptor 创建认证拦截器
func NewAuthInterceptor(jwtClient *jwt.Client, logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		// 检查是否是公开方法（不需要认证）
		if publicMethods[info.FullMethod] {
			return handler(ctx, req)
		}

		// 从 metadata 获取 authorization header
		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			logger.WarnContext(ctx, "Missing metadata",
				slog.String("method", info.FullMethod))
			return nil, status.Error(codes.Unauthenticated, "missing metadata")
		}

		// 获取 authorization token
		authHeaders := md.Get("authorization")
		if len(authHeaders) == 0 {
			logger.WarnContext(ctx, "Missing authorization header",
				slog.String("method", info.FullMethod))
			return nil, status.Error(codes.Unauthenticated, "missing authorization header")
		}

		authorization := authHeaders[0]

		// 验证 JWT Token
		claims, err := jwtClient.VerifyToken(authorization)
		if err != nil {
			logger.WarnContext(ctx, "Invalid token",
				slog.String("method", info.FullMethod),
				slog.String("error", err.Error()))
			return nil, status.Error(codes.Unauthenticated, "invalid token")
		}

		// 将 user_id 注入到 context
		ctx = grpccontext.WithUserID(ctx, claims.UserID)

		logger.DebugContext(ctx, "Request authenticated",
			slog.String("method", info.FullMethod),
			slog.String("user_id", claims.UserID.String()))

		return handler(ctx, req)
	}
}

// TODO 有了日志拦截器，我们手动日志记录的代码有些需要简化
// NewLoggingInterceptor 创建日志拦截器
func NewLoggingInterceptor(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		// 获取 user_id（如果已认证）
		var userID string
		if uid, ok := grpccontext.GetUserID(ctx); ok {
			userID = uid.String()
		}

		// 执行请求
		resp, err := handler(ctx, req)

		// 记录日志
		if err != nil {
			logger.ErrorContext(ctx, "gRPC request failed",
				slog.String("method", info.FullMethod),
				slog.String("user_id", userID),
				slog.String("error", err.Error()))
		} else {
			// 只在非 List/Get 方法时记录详细日志
			if !strings.Contains(info.FullMethod, "List") && !strings.Contains(info.FullMethod, "Get") {
				logger.InfoContext(ctx, "gRPC request completed",
					slog.String("method", info.FullMethod),
					slog.String("user_id", userID))
			}
		}

		return resp, err
	}
}

// TODO 只能拦截主线程的panic，不能拦截子协程的panic，后续需要做防护
// NewRecoveryInterceptor 创建 panic 恢复拦截器
func NewRecoveryInterceptor(logger *slog.Logger) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		req any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (resp any, err error) {
		defer func() {
			if r := recover(); r != nil {
				logger.ErrorContext(ctx, "Panic recovered in gRPC handler",
					slog.String("method", info.FullMethod),
					slog.Any("panic", r))
				err = status.Error(codes.Internal, "internal error")
			}
		}()

		return handler(ctx, req)
	}
}
