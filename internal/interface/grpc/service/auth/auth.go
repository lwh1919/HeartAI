package auth

import (
	"context"
	"fmt"
	"log/slog"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/biz/usecase"
	grpccontext "demo/internal/infra/server/context"
	"demo/pkg/storage"
)

// AuthService 认证服务
type AuthService struct {
	demov1.UnimplementedAuthServiceServer

	authUsecase *usecase.Auth
	stsClient   *storage.STSClient
	logger      *slog.Logger
}

func NewAuthService(
	authUsecase *usecase.Auth,
	stsClient *storage.STSClient,
	logger *slog.Logger,
) *AuthService {
	return &AuthService{
		authUsecase: authUsecase,
		stsClient:   stsClient,
		logger:      logger,
	}
}

// Login 登录（
func (s *AuthService) Login(
	ctx context.Context,
	req *demov1.LoginRequest,
) (*demov1.LoginResponse, error) {
	// 1. 协议转换：提取请求参数
	userIDStr := req.GetUserId()
	name := req.GetName()

	// 2. 调用应用层
	result, err := s.authUsecase.Login(ctx, userIDStr, name)
	if err != nil {
		return nil, err
	}

	// 3. 协议转换：组装响应
	return &demov1.LoginResponse{
		Token:     result.Token,
		UserId:    result.UserID.String(),
		UserName:  result.UserName,
		ExpiresAt: result.ExpiresAt.Unix(),
	}, nil
}

// GetCurrentUser 获取当前用户信息
func (s *AuthService) GetCurrentUser(
	ctx context.Context,
	req *demov1.GetCurrentUserRequest,
) (*demov1.GetCurrentUserResponse, error) {
	// 1. 从 context 获取 user_id
	userID, err := grpccontext.GetUserIDOrError(ctx)
	if err != nil {
		return nil, err
	}

	// 2. 调用应用层
	user, err := s.authUsecase.GetUserByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	// 3. 协议转换：组装响应
	return &demov1.GetCurrentUserResponse{
		UserId:   userID.String(),
		UserName: user.Name(),
	}, nil
}

// GetUploadCredentials 获取上传凭证（STS 临时凭证）
func (s *AuthService) GetUploadCredentials(
	ctx context.Context,
	req *demov1.GetUploadCredentialsRequest,
) (*demov1.GetUploadCredentialsResponse, error) {
	// 1. 验证用户身份（通过拦截器已验证）
	userID, err := grpccontext.GetUserIDOrError(ctx)
	if err != nil {
		return nil, err
	}

	s.logger.InfoContext(ctx, "Requesting upload credentials",
		slog.String("user_id", userID.String()))

	// 2. 调用 STS 客户端获取临时凭证
	credentials, err := s.stsClient.GetUploadCredentials(ctx)
	if err != nil {
		s.logger.ErrorContext(ctx, "Failed to get STS credentials",
			slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to get upload credentials: %w", err)
	}

	// 3. 协议转换：组装响应
	return &demov1.GetUploadCredentialsResponse{
		TmpSecretId:  credentials.TmpSecretID,
		TmpSecretKey: credentials.TmpSecretKey,
		SessionToken: credentials.SessionToken,
		ExpiredTime:  credentials.ExpiredTime,
		Bucket:       credentials.Bucket,
		Region:       credentials.Region,
		BucketUrl:    credentials.BucketURL,
	}, nil
}
