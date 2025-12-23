package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	domainuser "demo/internal/biz/domain/supporting/user"
	"demo/internal/biz/repo"
	"demo/internal/infra/jwt"

	"github.com/google/uuid"
)

// Auth 认证用例（应用层）
// 职责：认证流程编排（用户管理 + Token 生成）
type Auth struct {
	userRepo  repo.UserRepo
	jwtClient *jwt.Client
	logger    *slog.Logger
}

func NewAuth(
	userRepo repo.UserRepo,
	jwtClient *jwt.Client,
	logger *slog.Logger,
) *Auth {
	return &Auth{
		userRepo:  userRepo,
		jwtClient: jwtClient,
		logger:    logger,
	}
}

// LoginResult 登录结果
type LoginResult struct {
	UserID    uuid.UUID
	UserName  string
	Token     string
	ExpiresAt time.Time
}

// Login 登录用例（编排层）
func (uc *Auth) Login(
	ctx context.Context,
	userIDStr string,
	name string,
) (*LoginResult, error) {
	// 1. 解析/生成 UserID
	userID, err := uc.parseOrGenerateUserID(userIDStr)
	if err != nil {
		return nil, fmt.Errorf("invalid user_id: %w", err)
	}

	// 2. 获取或创建用户
	user, err := uc.getOrCreateUser(ctx, userID, name)
	if err != nil {
		return nil, err
	}

	// 3. 生成 Token
	token, expiresAt, err := uc.jwtClient.GenerateToken(userID)
	if err != nil {
		return nil, fmt.Errorf("failed to generate token: %w", err)
	}

	uc.logger.InfoContext(ctx, "User logged in",
		slog.String("user_id", userID.String()),
		slog.String("name", user.Name()))

	return &LoginResult{
		UserID:    userID,
		UserName:  user.Name(),
		Token:     token,
		ExpiresAt: expiresAt,
	}, nil
}

// GetUserByID 获取用户信息
func (uc *Auth) GetUserByID(ctx context.Context, userID uuid.UUID) (*domainuser.User, error) {
	return uc.userRepo.GetByID(ctx, userID)
}

// ============ 私有辅助方法 ============

// parseOrGenerateUserID 解析或生成用户 ID
func (uc *Auth) parseOrGenerateUserID(userIDStr string) (uuid.UUID, error) {
	if userIDStr == "" {
		// 业务规则：没有提供则生成新 ID
		return uuid.New(), nil
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid user_id format: %w", err)
	}

	return userID, nil
}

// getOrCreateUser 获取或创建用户（登录即注册业务规则）
func (uc *Auth) getOrCreateUser(
	ctx context.Context,
	userID uuid.UUID,
	name string,
) (*domainuser.User, error) {
	// 1. 尝试获取用户
	user, err := uc.userRepo.GetByID(ctx, userID)
	if err != nil && err != domainuser.ErrUserNotFound {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	// 2. 如果存在，直接返回
	if user != nil {
		return user, nil
	}

	// 3. 不存在则创建（登录即注册的业务规则）
	if name == "" {
		name = domainuser.GenerateDefaultName(userID)
	}

	user = domainuser.NewUserForCreate(userID, name)

	// 验证领域对象
	if err := user.Validate(); err != nil {
		return nil, err
	}

	// 持久化
	if err := uc.userRepo.Create(ctx, user); err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	uc.logger.InfoContext(ctx, "New user created",
		slog.String("user_id", userID.String()),
		slog.String("name", name))

	return user, nil
}
