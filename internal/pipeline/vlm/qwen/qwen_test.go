package qwen_test

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"demo/internal/config"
	"demo/internal/pipeline/interfaces"
	"demo/internal/pipeline/vlm/qwen"

	"github.com/stretchr/testify/require"
)

func init() {
	// 加载 .env 文件
	_ = config.LoadEnvFile("../../../../.env")
}

// TestQwenVLMClient_AnalyzeImage 测试图像分析（使用本地图片，自动上传到 COS）
func TestQwenVLMClient_AnalyzeImage(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	// 检查环境变量
	apiKey := os.Getenv("QWEN_API_KEY")
	apiURL := os.Getenv("QWEN_VLM_API_URL")
	model := os.Getenv("QWEN_VLM_MODEL")
	cosSecretID := os.Getenv("COS_SECRET_ID")

	if apiKey == "" || apiKey == "your_qwen_api_key_here" ||
		apiURL == "" || model == "" || cosSecretID == "" {
		t.Skip("QWEN VLM or COS credentials not configured, skipping integration test")
		return
	}

	// 创建客户端
	client, err := qwen.NewQwenVLMClient(logger)
	require.NoError(t, err)
	require.NotNil(t, client)

	// 读取测试图片
	imageData, err := os.ReadFile("/Users/lwhhhhh/godev/gotest/workspace/input/2162a8793943946f14fcbac9f6de2cd0.jpg")
	if err != nil {
		t.Skipf("Test image not found: %v", err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 初始化客户端
	client.Init(interfaces.VLMClientParams{
		ReqCtx: ctx,
		ReqID:  "test-vlm-analyze",
		Prompt: "用一句话描述图片中的人物表情、穿着、肢体语言和周遭环境",
	})

	// 分析图像（内部会自动上传到 COS）
	response, err := client.AnalyzeImage(imageData)
	require.NoError(t, err)
	require.NoError(t, response.Error)
	require.NotEmpty(t, response.Description, "Should receive image description")

	logger.Info("✅ VLM analysis result",
		slog.String("description", response.Description))
}

// TestQwenVLMClient_InterfaceImplementation 测试接口实现
func TestQwenVLMClient_InterfaceImplementation(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	// 临时设置环境变量（用于测试）
	os.Setenv("QWEN_VLM_API_URL", "https://dashscope.aliyuncs.com/compatible-mode/v1")
	os.Setenv("QWEN_API_KEY", "test-key")
	os.Setenv("QWEN_VLM_MODEL", "qwen3-vl-plus")
	os.Setenv("COS_SECRET_ID", "test-id")
	os.Setenv("COS_SECRET_KEY", "test-key")
	os.Setenv("COS_REGION", "ap-guangzhou")
	os.Setenv("COS_BUCKET", "test-bucket")

	client, err := qwen.NewQwenVLMClient(logger)
	require.NoError(t, err)
	require.NotNil(t, client)

	// 编译时接口检查
	var _ interfaces.VLMClient = client

	// 测试 ProviderName
	providerName := client.ProviderName()
	require.NotEmpty(t, providerName)

	logger.Info("✅ Interface implementation test passed")
}
