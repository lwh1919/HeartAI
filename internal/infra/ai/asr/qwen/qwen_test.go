package qwen_test

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"demo/internal/infra/ai/asr/qwen"
	"demo/pkg/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	// 加载 .env 文件（集成测试时需要）
	_ = config.LoadEnvFile("../../../../../.env")
}

// ========================================
// 单元测试（快速、无外部依赖）
// ========================================

// ========================================
// 集成测试（需要真实 API、较慢）
// ========================================

// TestQwenASRClient_Integration_WithURL 集成测试：真实 API 调用
//
// 运行方式：
//
//	go test -v -run=TestQwenASRClient_Integration  # 只运行集成测试
//	go test -v -short                              # 跳过集成测试
func TestQwenASRClient_Integration_WithURL(t *testing.T) {
	// ✅ 使用 testing.Short() 跳过耗时的集成测试
	if testing.Short() {
		t.Fatal("Skipping integration test in short mode")
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	// 检查必需的配置
	apiKey := os.Getenv("QWEN_API_KEY")
	if apiKey == "" || apiKey == "your_qwen_api_key_here" {
		t.Fatal("QWEN_API_KEY not configured, skipping integration test")
	}

	audioURL := os.Getenv("TEST_AUDIO_URL")
	if audioURL == "" || audioURL == "https://your-bucket.cos.ap-guangzhou.myqcloud.com/audio/test.m4a" {
		t.Fatal("TEST_AUDIO_URL not configured, skipping integration test")
	}

	// 创建客户端
	client := qwen.NewQwenASRClient(logger)
	require.NotNil(t, client)

	// 执行真实的 ASR 调用
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	text, err := client.SendAudio(ctx, "test-integration", audioURL)

	// 断言
	require.NoError(t, err, "ASR API should not return error")
	assert.NotEmpty(t, text, "transcription should not be empty")

	t.Logf("✅ Transcription: %s", text)
}
