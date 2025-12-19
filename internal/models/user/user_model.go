package user

import (
	"context"
	"log/slog"
	"time"

	"demo/ent"
	entUser "demo/ent/user"

	"github.com/google/uuid"
)

// UserModel 用户数据访问层
type UserModel struct {
	client *ent.Client
	logger *slog.Logger
}

// NewUserModel 创建 UserModel
func NewUserModel(client *ent.Client, logger *slog.Logger) *UserModel {
	return &UserModel{
		client: client,
		logger: logger,
	}
}

// GetByID 根据 ID 获取用户
func (m *UserModel) GetByID(ctx context.Context, id uuid.UUID) (*ent.User, error) {
	user, err := m.client.User.Query().
		Where(entUser.IDEQ(id)).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return user, nil
}

// Create 创建用户
func (m *UserModel) Create(ctx context.Context, id uuid.UUID, name string) (*ent.User, error) {
	now := time.Now()
	return m.client.User.Create().
		SetID(id).
		SetName(name).
		SetCreatedAt(now).
		SetUpdatedAt(now).
		Save(ctx)
}

// Update 更新用户名称
func (m *UserModel) Update(ctx context.Context, id uuid.UUID, name string) (*ent.User, error) {
	return m.client.User.UpdateOneID(id).
		SetName(name).
		SetUpdatedAt(time.Now()).
		Save(ctx)
}

// List 获取用户列表
func (m *UserModel) List(ctx context.Context, limit, offset int) ([]*ent.User, error) {
	return m.client.User.Query().
		Limit(limit).
		Offset(offset).
		Order(entUser.ByCreatedAt()).
		All(ctx)
}
