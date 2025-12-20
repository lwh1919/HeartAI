package auth

import (
	"context"
	"fmt"
	"log/slog"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/data"
	"demo/internal/infra/jwt"
	grpccontext "demo/internal/interface/grpc/context"

	"github.com/google/uuid"
)

// AuthService 认证服务
type AuthService struct {
	demov1.UnimplementedAuthServiceServer

	userData  *data.UserData
	jwtClient *jwt.Client
	logger    *slog.Logger
}

// NewAuthService 创建认证服务
func NewAuthService(userData *data.UserData, jwtClient *jwt.Client, logger *slog.Logger) *AuthService {
	return &AuthService{
		userData:  userData,
		jwtClient: jwtClient,
		logger:    logger,
	}
}

// Login 登录（通过 user_id 获取 JWT Token）
func (s *AuthService) Login(ctx context.Context, req *demov1.LoginRequest) (*demov1.LoginResponse, error) {
	var userID uuid.UUID
	var err error

	// 解析 user_id（可选，如果为空则创建新用户）
	if req.GetUserId() == "" {
		// 没有提供 user_id，创建新用户
		userID = uuid.New()
		s.logger.InfoContext(ctx, "Creating new user",
			slog.String("user_id", userID.String()))
	} else {
		// 解析提供的 user_id
		userID, err = uuid.Parse(req.GetUserId())
		if err != nil {
			return nil, fmt.Errorf("invalid user_id format: %w", err)
		}
	}

	// 查询用户是否存在
	entUser, err := s.userData.GetByID(ctx, userID)
	if err != nil {
		s.logger.ErrorContext(ctx, "Failed to get user",
			slog.String("user_id", userID.String()),
			slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	// 用户不存在则创建（登录即注册）
	if entUser == nil {
		name := req.GetName()
		if name == "" {
			name = fmt.Sprintf("User-%s", userID.String()[:8])
		}

		entUser, err = s.userData.Create(ctx, userID, name)
		if err != nil {
			s.logger.ErrorContext(ctx, "Failed to create user",
				slog.String("user_id", userID.String()),
				slog.String("error", err.Error()))
			return nil, fmt.Errorf("failed to create user: %w", err)
		}

		s.logger.InfoContext(ctx, "New user created",
			slog.String("user_id", userID.String()),
			slog.String("name", name))
	}

	// 生成 JWT Token
	token, expiresAt, err := s.jwtClient.GenerateToken(userID)
	if err != nil {
		s.logger.ErrorContext(ctx, "Failed to generate token",
			slog.String("user_id", userID.String()),
			slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to generate token: %w", err)
	}

	s.logger.InfoContext(ctx, "User logged in",
		slog.String("user_id", userID.String()),
		slog.String("name", entUser.Name))

	return &demov1.LoginResponse{
		Token:     token,
		UserId:    userID.String(),
		UserName:  entUser.Name,
		ExpiresAt: expiresAt.Unix(),
	}, nil
}

// GetCurrentUser 获取当前用户信息
func (s *AuthService) GetCurrentUser(ctx context.Context, req *demov1.GetCurrentUserRequest) (*demov1.GetCurrentUserResponse, error) {
	// 从 context 获取 user_id（由拦截器注入）
	userID, err := grpccontext.GetUserIDOrError(ctx)
	if err != nil {
		return nil, err
	}

	// 获取用户信息
	entUser, err := s.userData.GetByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	if entUser == nil {
		return nil, fmt.Errorf("user not found")
	}

	return &demov1.GetCurrentUserResponse{
		UserId:   userID.String(),
		UserName: entUser.Name,
	}, nil
}
