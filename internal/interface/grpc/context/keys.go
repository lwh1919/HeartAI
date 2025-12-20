package grpccontext

import (
	"context"
	"fmt"

	"github.com/google/uuid"
)

// Context Key 定义（私有）
type contextKey string

const (
	userIDKey contextKey = "user_id"
)

// WithUserID 将用户 ID 注入 Context
func WithUserID(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, userIDKey, userID)
}

// GetUserID 从 Context 获取用户 ID（安全）
func GetUserID(ctx context.Context) (uuid.UUID, bool) {
	userID, ok := ctx.Value(userIDKey).(uuid.UUID)
	return userID, ok
}

// GetUserIDOrError 从 Context 获取用户 ID（返回错误）
func GetUserIDOrError(ctx context.Context) (uuid.UUID, error) {
	userID, ok := GetUserID(ctx)
	if !ok {
		return uuid.Nil, fmt.Errorf("user not authenticated")
	}
	return userID, nil
}
