package data

import (
	"context"
	"log/slog"
	"time"

	"demo/internal/data/ent"
	entUser "demo/internal/data/ent/user"

	"github.com/google/uuid"
)

// UserData 用户数据访问层
type UserData struct {
	db     *ent.Client
	logger *slog.Logger
}

// NewUserData 创建 UserData
func NewUserData(data *Data) *UserData {
	return &UserData{
		db:     data.DB(),
		logger: data.Logger(),
	}
}

// GetByID 根据 ID 获取用户
func (d *UserData) GetByID(ctx context.Context, id uuid.UUID) (*ent.User, error) {
	user, err := d.db.User.Query().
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
func (d *UserData) Create(ctx context.Context, id uuid.UUID, name string) (*ent.User, error) {
	now := time.Now()
	return d.db.User.Create().
		SetID(id).
		SetName(name).
		SetCreatedAt(now).
		SetUpdatedAt(now).
		Save(ctx)
}

// Update 更新用户名称
func (d *UserData) Update(ctx context.Context, id uuid.UUID, name string) (*ent.User, error) {
	return d.db.User.UpdateOneID(id).
		SetName(name).
		SetUpdatedAt(time.Now()).
		Save(ctx)
}

// List 获取用户列表
func (d *UserData) List(ctx context.Context, limit, offset int) ([]*ent.User, error) {
	return d.db.User.Query().
		Limit(limit).
		Offset(offset).
		Order(entUser.ByCreatedAt()).
		All(ctx)
}
