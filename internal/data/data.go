package data

import (
	"demo/internal/data/ent"
	"log/slog"
)

// Data 数据访问统一入口
// 职责：管理数据库连接，为所有 Repository 提供基础设施
type Data struct {
	db     *ent.Client
	logger *slog.Logger
}

// NewData 创建 Data 实例
func NewData(db *ent.Client, logger *slog.Logger) *Data {
	return &Data{
		db:     db,
		logger: logger,
	}
}

// DB 获取数据库客户端（供 Repository 使用）
func (d *Data) DB() *ent.Client {
	return d.db
}

// Logger 获取日志器（供 Repository 使用）
func (d *Data) Logger() *slog.Logger {
	return d.logger
}
