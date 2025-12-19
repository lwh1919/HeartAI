package configkv

import (
	"context"
	"fmt"
	"log/slog"

	demov1 "demo/api/generated/demo/v1"
	"demo/ent"
	configkvmodel "demo/internal/models/configkv"

	"github.com/google/uuid"
)

// ConfigKVService ConfigKV 服务
type ConfigKVService struct {
	demov1.UnimplementedConfigKVServiceServer

	model  *configkvmodel.ConfigKVModel
	logger *slog.Logger
}

// NewConfigKVService 创建 ConfigKV 服务
func NewConfigKVService(model *configkvmodel.ConfigKVModel, logger *slog.Logger) *ConfigKVService {
	return &ConfigKVService{
		model:  model,
		logger: logger,
	}
}

// CreateConfigKV 创建配置
func (s *ConfigKVService) CreateConfigKV(ctx context.Context, req *demov1.CreateConfigKVRequest) (*demov1.CreateConfigKVResponse, error) {
	config, err := s.model.Create(ctx, configkvmodel.CreateParams{
		Key:         req.GetKey(),
		Value:       req.GetValue(),
		Description: req.GetDescription(),
	})
	if err != nil {
		s.logger.ErrorContext(ctx, "Failed to create config",
			slog.String("key", req.GetKey()),
			slog.String("error", err.Error()))
		return nil, fmt.Errorf("failed to create config: %w", err)
	}

	s.logger.InfoContext(ctx, "Config created",
		slog.String("key", req.GetKey()))

	return &demov1.CreateConfigKVResponse{
		Config: entityToProto(config),
	}, nil
}

// GetConfigKV 获取配置（按 ID）
func (s *ConfigKVService) GetConfigKV(ctx context.Context, req *demov1.GetConfigKVRequest) (*demov1.GetConfigKVResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid config id: %w", err)
	}

	config, err := s.model.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get config: %w", err)
	}
	if config == nil {
		return nil, fmt.Errorf("config not found")
	}

	return &demov1.GetConfigKVResponse{
		Config: entityToProto(config),
	}, nil
}

// GetConfigKVByKey 根据 key 获取配置
func (s *ConfigKVService) GetConfigKVByKey(ctx context.Context, req *demov1.GetConfigKVByKeyRequest) (*demov1.GetConfigKVByKeyResponse, error) {
	config, err := s.model.GetByKey(ctx, req.GetKey())
	if err != nil {
		return nil, fmt.Errorf("failed to get config: %w", err)
	}
	if config == nil {
		return nil, fmt.Errorf("config not found")
	}

	return &demov1.GetConfigKVByKeyResponse{
		Config: entityToProto(config),
	}, nil
}

// ListConfigKVs 列表配置
func (s *ConfigKVService) ListConfigKVs(ctx context.Context, req *demov1.ListConfigKVsRequest) (*demov1.ListConfigKVsResponse, error) {
	configs, err := s.model.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list configs: %w", err)
	}

	return &demov1.ListConfigKVsResponse{
		Configs: entitiesToProto(configs),
		Pagination: &demov1.PaginationResponse{
			TotalCount: int32(len(configs)),
		},
	}, nil
}

// UpdateConfigKV 更新配置
func (s *ConfigKVService) UpdateConfigKV(ctx context.Context, req *demov1.UpdateConfigKVRequest) (*demov1.UpdateConfigKVResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid config id: %w", err)
	}

	// 获取现有配置
	existing, err := s.model.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get config: %w", err)
	}
	if existing == nil {
		return nil, fmt.Errorf("config not found")
	}

	// 构建更新参数
	params := configkvmodel.UpdateParams{}
	if req.Value != nil {
		params.Value = req.Value
	}
	if req.Description != nil {
		params.Description = req.Description
	}

	config, err := s.model.Update(ctx, existing.Key, params)
	if err != nil {
		return nil, fmt.Errorf("failed to update config: %w", err)
	}

	s.logger.InfoContext(ctx, "Config updated",
		slog.String("key", existing.Key))

	return &demov1.UpdateConfigKVResponse{
		Config: entityToProto(config),
	}, nil
}

// DeleteConfigKV 删除配置
func (s *ConfigKVService) DeleteConfigKV(ctx context.Context, req *demov1.DeleteConfigKVRequest) (*demov1.DeleteConfigKVResponse, error) {
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, fmt.Errorf("invalid config id: %w", err)
	}

	// 获取现有配置
	existing, err := s.model.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get config: %w", err)
	}
	if existing == nil {
		return nil, fmt.Errorf("config not found")
	}

	err = s.model.Delete(ctx, existing.Key)
	if err != nil {
		return nil, fmt.Errorf("failed to delete config: %w", err)
	}

	s.logger.InfoContext(ctx, "Config deleted",
		slog.String("key", existing.Key))

	return &demov1.DeleteConfigKVResponse{}, nil
}

// ========================================
// Helper functions
// ========================================

func entityToProto(c *ent.ConfigKV) *demov1.ConfigKV {
	if c == nil {
		return nil
	}
	return &demov1.ConfigKV{
		Id:          c.ID.String(),
		Key:         c.Key,
		Value:       c.Value,
		Description: c.Description,
		CreatedAt:   c.CreatedAt.Unix(),
		UpdatedAt:   c.UpdatedAt.Unix(),
	}
}

func entitiesToProto(configs []*ent.ConfigKV) []*demov1.ConfigKV {
	result := make([]*demov1.ConfigKV, len(configs))
	for i, c := range configs {
		result[i] = entityToProto(c)
	}
	return result
}
