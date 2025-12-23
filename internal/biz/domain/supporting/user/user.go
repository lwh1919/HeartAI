package user

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

// User 用户聚合根（充血领域模型）
// 职责：封装用户相关的业务规则和行为
type User struct {
	// 不可变标识
	id uuid.UUID

	// 可变状态
	name      string
	createdAt time.Time
	updatedAt time.Time
}

// NewUser 工厂方法（从数据库加载）
func NewUser(id uuid.UUID, name string, createdAt, updatedAt time.Time) *User {
	return &User{
		id:        id,
		name:      name,
		createdAt: createdAt,
		updatedAt: updatedAt,
	}
}

// NewUserForCreate 创建新用户（工厂方法）
func NewUserForCreate(id uuid.UUID, name string) *User {
	now := time.Now()
	return &User{
		id:        id,
		name:      name,
		createdAt: now,
		updatedAt: now,
	}
}

// Getters
func (u *User) ID() uuid.UUID        { return u.id }
func (u *User) Name() string         { return u.name }
func (u *User) CreatedAt() time.Time { return u.createdAt }
func (u *User) UpdatedAt() time.Time { return u.updatedAt }

// UpdateName 更新用户名（业务行为）
func (u *User) UpdateName(name string) error {
	if name == "" {
		return ErrUserNameRequired
	}
	u.name = name
	u.updatedAt = time.Now()
	return nil
}

// GenerateDefaultName 生成默认用户名（业务规则）
func GenerateDefaultName(id uuid.UUID) string {
	return fmt.Sprintf("User-%s", id.String()[:8])
}

// Validate 验证领域对象完整性
func (u *User) Validate() error {
	if u.id == uuid.Nil {
		return ErrInvalidUserID
	}
	if u.name == "" {
		return ErrUserNameRequired
	}
	return nil
}
