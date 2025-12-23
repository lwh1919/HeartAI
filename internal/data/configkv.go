package data

import (
	"context"
	"log/slog"
	"time"

	"demo/internal/data/ent"
	entConfigKV "demo/internal/data/ent/configkv"

	"github.com/google/uuid"
)

// ConfigKVData 配置键值对数据访问层
type ConfigKVData struct {
	db     *ent.Client
	logger *slog.Logger
}

// NewConfigKVData 创建 ConfigKVData
func NewConfigKVData(data *Data) *ConfigKVData {
	return &ConfigKVData{
		db:     data.DB(),
		logger: data.Logger(),
	}
}

// GetByKey 根据 key 获取配置
func (d *ConfigKVData) GetByKey(ctx context.Context, key string) (*ent.ConfigKV, error) {
	if key == "" {
		return nil, nil
	}

	config, err := d.db.ConfigKV.Query().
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
func (d *ConfigKVData) GetByID(ctx context.Context, id uuid.UUID) (*ent.ConfigKV, error) {
	config, err := d.db.ConfigKV.Query().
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
func (d *ConfigKVData) List(ctx context.Context) ([]*ent.ConfigKV, error) {
	return d.db.ConfigKV.Query().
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
func (d *ConfigKVData) Create(ctx context.Context, params CreateParams) (*ent.ConfigKV, error) {
	now := time.Now()
	return d.db.ConfigKV.Create().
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
func (d *ConfigKVData) Update(ctx context.Context, key string, params UpdateParams) (*ent.ConfigKV, error) {
	config, err := d.GetByKey(ctx, key)
	if err != nil {
		return nil, err
	}
	if config == nil {
		return nil, nil
	}

	update := d.db.ConfigKV.UpdateOneID(config.ID).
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
func (d *ConfigKVData) Upsert(ctx context.Context, params CreateParams) (*ent.ConfigKV, error) {
	now := time.Now()

	// 尝试创建，如果 key 已存在则更新
	err := d.db.ConfigKV.Create().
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
	return d.GetByKey(ctx, params.Key)
}

// Delete 软删除配置
func (d *ConfigKVData) Delete(ctx context.Context, key string) error {
	config, err := d.GetByKey(ctx, key)
	if err != nil {
		return err
	}
	if config == nil {
		return nil
	}

	return d.db.ConfigKV.UpdateOneID(config.ID).
		SetDeletedAt(time.Now()).
		Exec(ctx)
}



