package repo

import (
	"context"

	"demo/internal/biz/domain/supporting/user"

	"github.com/google/uuid"
)

// UserRepo 用户仓储接口
type UserRepo interface {
	// GetByID 根据 ID 获取用户
	GetByID(ctx context.Context, id uuid.UUID) (*user.User, error)

	// Create 创建用户
	Create(ctx context.Context, u *user.User) error

	// Update 更新用户
	Update(ctx context.Context, u *user.User) error
}
