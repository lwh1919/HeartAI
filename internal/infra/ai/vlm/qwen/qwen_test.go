package qwen_test

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"demo/internal/infra/ai/vlm/qwen"
	"demo/pkg/config"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	_ = config.LoadEnvFile("../../../../../.env")
}

// ========================================
// 单元测试（快速、无外部依赖）
// ========================================

// ========================================
// 集成测试（需要真实 API、较慢）
// ========================================

// TestQwenVLMClient_Integration_AnalyzeImage 集成测试：图像分析
//
// 运行方式：
//
//	go test -v -run=Integration            # 只运行集成测试
//	go test -v -short                      # 跳过集成测试
func TestQwenVLMClient_Integration_AnalyzeImage(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	// 检查必需的配置
	apiKey := os.Getenv("QWEN_API_KEY")
	if apiKey == "" || apiKey == "your_qwen_api_key_here" {
		t.Fatalf("QWEN_API_KEY not configured")
	}

	apiURL := os.Getenv("QWEN_VLM_API_URL")
	if apiURL == "" {
		t.Fatalf("QWEN_VLM_API_URL not configured")
	}

	imageURL := os.Getenv("TEST_IMAGE_URL")
	if imageURL == "" {
		t.Fatalf("TEST_IMAGE_URL not configured")
	}

	// 创建客户端（无状态，无需初始化）
	client, err := qwen.NewQwenVLMClient(logger)
	require.NoError(t, err)
	require.NotNil(t, client)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 分析图像（无状态调用，每次传入 prompt）
	prompt := "描述图片中的主要内容"
	response, err := client.AnalyzeImage(ctx, imageURL, prompt)

	// 断言
	require.NoError(t, err)
	require.NoError(t, response.Error)
	assert.NotEmpty(t, response.Description, "should receive image description")

	t.Logf("✅ Description: %s", response.Description)
}
