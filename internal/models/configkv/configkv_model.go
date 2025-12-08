package configkv

import (
	"context"
	"log/slog"
	"time"

	"demo/ent"
	entConfigKV "demo/ent/configkv"

	"github.com/google/uuid"
)

// ConfigKVModel 配置键值对数据访问层
type ConfigKVModel struct {
	client *ent.Client
	logger *slog.Logger
}

// NewConfigKVModel 创建 ConfigKVModel
func NewConfigKVModel(client *ent.Client, logger *slog.Logger) *ConfigKVModel {
	return &ConfigKVModel{
		client: client,
		logger: logger,
	}
}

// GetByKey 根据 key 获取配置
func (m *ConfigKVModel) GetByKey(ctx context.Context, key string) (*ent.ConfigKV, error) {
	if key == "" {
		return nil, nil
	}

	config, err := m.client.ConfigKV.Query().
		Where(entConfigKV.KeyEQ(key), entConfigKV.DeletedAtIsNil()).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, nil // 未找到返回 nil，不是错误
		}
		return nil, err
	}

	return config, nil
}

// GetByID 根据 ID 获取配置
func (m *ConfigKVModel) GetByID(ctx context.Context, id uuid.UUID) (*ent.ConfigKV, error) {
	config, err := m.client.ConfigKV.Query().
		Where(entConfigKV.IDEQ(id), entConfigKV.DeletedAtIsNil()).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}

	return config, nil
}

// List 获取所有配置
func (m *ConfigKVModel) List(ctx context.Context) ([]*ent.ConfigKV, error) {
	return m.client.ConfigKV.Query().
		Where(entConfigKV.DeletedAtIsNil()).
		Order(entConfigKV.ByKey()).
		All(ctx)
}

// CreateParams 创建配置参数
type CreateParams struct {
	Key         string
	Value       string
	Description string
}

// Create 创建配置
func (m *ConfigKVModel) Create(ctx context.Context, params CreateParams) (*ent.ConfigKV, error) {
	now := time.Now()
	return m.client.ConfigKV.Create().
		SetKey(params.Key).
		SetValue(params.Value).
		SetDescription(params.Description).
		SetCreatedAt(now).
		SetUpdatedAt(now).
		Save(ctx)
}

// UpdateParams 更新配置参数
type UpdateParams struct {
	Value       *string
	Description *string
}

// Update 更新配置
func (m *ConfigKVModel) Update(ctx context.Context, key string, params UpdateParams) (*ent.ConfigKV, error) {
	config, err := m.GetByKey(ctx, key)
	if err != nil {
		return nil, err
	}
	if config == nil {
		return nil, nil
	}

	update := m.client.ConfigKV.UpdateOneID(config.ID).
		SetUpdatedAt(time.Now())

	if params.Value != nil {
		update = update.SetValue(*params.Value)
	}
	if params.Description != nil {
		update = update.SetDescription(*params.Description)
	}

	return update.Save(ctx)
}

// Upsert 创建或更新配置
func (m *ConfigKVModel) Upsert(ctx context.Context, params CreateParams) (*ent.ConfigKV, error) {
	now := time.Now()

	// 尝试创建，如果 key 已存在则更新
	err := m.client.ConfigKV.Create().
		SetKey(params.Key).
		SetValue(params.Value).
		SetDescription(params.Description).
		SetCreatedAt(now).
		SetUpdatedAt(now).
		OnConflictColumns(entConfigKV.FieldKey).
		UpdateNewValues().
		Exec(ctx)
	if err != nil {
		return nil, err
	}

	// 返回更新后的记录
	return m.GetByKey(ctx, params.Key)
}

// Delete 软删除配置
func (m *ConfigKVModel) Delete(ctx context.Context, key string) error {
	config, err := m.GetByKey(ctx, key)
	if err != nil {
		return err
	}
	if config == nil {
		return nil
	}

	return m.client.ConfigKV.UpdateOneID(config.ID).
		SetDeletedAt(time.Now()).
		Exec(ctx)
}

