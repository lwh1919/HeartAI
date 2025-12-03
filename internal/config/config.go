package config

import (
	"fmt"
	"log/slog"
	"sync"

	"github.com/fsnotify/fsnotify"
	"github.com/spf13/viper"
)

// Config 全局配置结构
type Config struct {
	Server    ServerConfig    `yaml:"server"`
	Database  DatabaseConfig  `yaml:"database"`
	Log       LogConfig       `yaml:"log"`
	Providers ProvidersConfig `yaml:"providers"`
	WebSocket WebSocketConfig `yaml:"websocket"`
}

// ServerConfig HTTP 服务器配置
type ServerConfig struct {
	Port int    `yaml:"port"`
	Host string `yaml:"host"`
}

// DatabaseConfig 数据库配置
type DatabaseConfig struct {
	Host         string `yaml:"host"`
	Port         int    `yaml:"port"`
	User         string `yaml:"user"`
	Password     string `yaml:"password"`
	Database     string `yaml:"database"`
	SSLMode      string `yaml:"sslmode"`
	MaxOpenConns int    `yaml:"max_open_conns"`
	MaxIdleConns int    `yaml:"max_idle_conns"`
}

// LogConfig 日志配置
type LogConfig struct {
	Level  string `yaml:"level"`  // debug, info, warn, error
	Format string `yaml:"format"` // json, text
}

// ProvidersConfig AI Provider 配置
type ProvidersConfig struct {
	Doubao    ProviderConfig `yaml:"doubao"`
	QwenASR   ProviderConfig `yaml:"qwen_asr"`
	DoubaoTTS ProviderConfig `yaml:"doubao_tts"`
	QwenVLM   ProviderConfig `yaml:"qwen_vlm"`
}

// ProviderConfig 单个 Provider 配置
type ProviderConfig struct {
	APIURL string `yaml:"api_url"`
	APIKey string `yaml:"api_key"`
	Model  string `yaml:"model"`
}

// WebSocketConfig WebSocket 配置
type WebSocketConfig struct {
	ReadBufferSize  int    `yaml:"read_buffer_size"`
	WriteBufferSize int    `yaml:"write_buffer_size"`
	PingInterval    string `yaml:"ping_interval"`
	PongWait        string `yaml:"pong_wait"`
	WriteWait       string `yaml:"write_wait"`
}

// ConfigManager 配置管理器（支持热更新）
type ConfigManager struct {
	config *Config
	mu     sync.RWMutex
	logger *slog.Logger
}

var (
	globalManager *ConfigManager
	once          sync.Once
)

// LoadConfig 从 config.yaml 加载配置（兼容旧版本）
func LoadConfig() (*Config, error) {
	return loadConfigInternal()
}

// LoadConfigWithHotReload 加载配置并启用热更新
func LoadConfigWithHotReload(logger *slog.Logger) (*Config, error) {
	// 使用单例模式初始化全局配置管理器
	var initErr error
	once.Do(func() {
		cfg, err := loadConfigInternal()
		if err != nil {
			initErr = err
			return
		}

		globalManager = &ConfigManager{
			config: cfg,
			logger: logger,
		}

		// 启用热更新
		viper.WatchConfig()
		viper.OnConfigChange(func(e fsnotify.Event) {
			globalManager.onConfigChange(e)
		})

		logger.Info("Config hot-reload enabled",
			slog.String("file", viper.ConfigFileUsed()),
		)
	})

	if initErr != nil {
		return nil, initErr
	}

	return globalManager.GetConfig(), nil
}

// GetGlobalConfig 获取全局配置（线程安全）
func GetGlobalConfig() *Config {
	if globalManager == nil {
		return nil
	}
	return globalManager.GetConfig()
}

// loadConfigInternal 内部配置加载函数
func loadConfigInternal() (*Config, error) {
	// 设置配置文件
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath("./conf")
	viper.AddConfigPath("../conf")
	viper.AddConfigPath("../../conf")

	// 读取配置文件
	if err := viper.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// 解析配置
	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	// 验证配置
	if err := validateConfig(&cfg); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return &cfg, nil
}

// GetConfig 获取当前配置（线程安全）
func (m *ConfigManager) GetConfig() *Config {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// 返回配置的副本，避免外部修改
	cfg := *m.config
	return &cfg
}

// onConfigChange 配置文件变更回调
func (m *ConfigManager) onConfigChange(e fsnotify.Event) {
	m.logger.Info("Config file changed, reloading...",
		slog.String("file", e.Name),
		slog.String("operation", e.Op.String()),
	)

	// 重新加载配置
	var newCfg Config
	if err := viper.Unmarshal(&newCfg); err != nil {
		m.logger.Error("Failed to unmarshal new config",
			slog.String("error", err.Error()),
		)
		return
	}

	// 验证新配置
	if err := validateConfig(&newCfg); err != nil {
		m.logger.Error("New config validation failed, keeping old config",
			slog.String("error", err.Error()),
		)
		return
	}

	// 原子更新配置
	m.mu.Lock()
	oldCfg := m.config
	m.config = &newCfg
	m.mu.Unlock()

	m.logger.Info("Config reloaded successfully",
		slog.String("old_log_level", oldCfg.Log.Level),
		slog.String("new_log_level", newCfg.Log.Level),
	)
}

// validateConfig 验证配置是否合法
func validateConfig(cfg *Config) error {
	// 验证服务器配置
	if cfg.Server.Port <= 0 || cfg.Server.Port > 65535 {
		return fmt.Errorf("invalid server port: %d", cfg.Server.Port)
	}

	// 验证数据库配置
	if cfg.Database.Host == "" {
		return fmt.Errorf("database host is required")
	}
	if cfg.Database.Database == "" {
		return fmt.Errorf("database name is required")
	}

	// 验证日志配置
	validLogLevels := map[string]bool{"debug": true, "info": true, "warn": true, "error": true}
	if !validLogLevels[cfg.Log.Level] {
		return fmt.Errorf("invalid log level: %s", cfg.Log.Level)
	}

	validLogFormats := map[string]bool{"json": true, "text": true}
	if !validLogFormats[cfg.Log.Format] {
		return fmt.Errorf("invalid log format: %s", cfg.Log.Format)
	}

	return nil
}
