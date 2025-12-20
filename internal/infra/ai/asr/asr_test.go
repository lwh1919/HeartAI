package asr_test

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"demo/internal/infra/ai/asr"
	"demo/internal/infra/ai/asr/mock"
	"demo/internal/infra/ai/asr/qwen"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setup() (*asr.Registry, *slog.Logger) {
	registry := asr.NewRegistry()
	mock.RegisterTo(registry)
	qwen.RegisterTo(registry)
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	return registry, logger
}

// 测试注册和创建
func TestProviderRegistration(t *testing.T) {
	registry, logger := setup()

	tests := []struct {
		register string // 注册名称
		provider string // ProviderName() 返回值
	}{
		{"mock", "mock"},
		{"qwen", "qwen3-asr-flash"}, // ✅ 修复：使用实际的模型名称
	}

	for _, tt := range tests {
		client, err := registry.Create(tt.register, logger, "")
		require.NoError(t, err)
		assert.Equal(t, tt.provider, client.ProviderName())
	}
}

// 测试客户端可用性
func TestClientUsability(t *testing.T) {
	registry, logger := setup()
	client, _ := registry.Create("mock", logger, "")

	text, err := client.SendAudio(context.Background(), "test", "http://example.com/test.mp3")

	require.NoError(t, err)
	assert.Contains(t, text, "模拟")
}
