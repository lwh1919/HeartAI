package qwen_test

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"demo/internal/config"
	"demo/internal/pipeline/asr/qwen"
	"demo/internal/pipeline/interfaces"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	// 加载 .env 文件
	_ = config.LoadEnvFile("../../../../.env")
}

// TestQwenASRClient_WithURL 测试使用公网 URL 进行识别（qwen3-asr-flash）
func TestQwenASRClient_WithURL(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	// 检查配置
	apiKey := os.Getenv("QWEN_API_KEY")
	if apiKey == "" || apiKey == "your_qwen_api_key_here" {
		t.Skip("QWEN_API_KEY not configured")
		return
	}

	// 从环境变量读取测试音频 URL
	audioURL := os.Getenv("TEST_AUDIO_URL")
	if audioURL == "" || audioURL == "https://your-bucket.cos.ap-guangzhou.myqcloud.com/audio/test.m4a" {
		t.Skip("TEST_AUDIO_URL not configured, please upload audio to COS and set the URL")
		return
	}

	// 创建 ASR 客户端
	client := qwen.NewQwenASRClient(logger)
	require.NotNil(t, client)
	assert.Equal(t, "qwen3-asr-flash", client.ProviderName())

	// 使用 URL 进行识别
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	// 传入 URL（字符串）
	text, err := client.SendAudio(ctx, "test-url", audioURL)
	if err != nil {
		t.Fatalf("API error: %v", err)
	}

	assert.NotEmpty(t, text)
	t.Logf("✅ Transcription: %s", text)
}

// TestQwenASRClient_InterfaceImplementation 测试接口实现
func TestQwenASRClient_InterfaceImplementation(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	client := qwen.NewQwenASRClient(logger)

	// 编译时接口检查
	var _ interfaces.ASRClient = client
}
