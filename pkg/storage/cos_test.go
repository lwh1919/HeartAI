package storage_test

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"demo/internal/config"
	"demo/pkg/storage"

	"github.com/stretchr/testify/require"
)

func init() {
	_ = config.LoadEnvFile("../../.env")
}

// TestCOSUploadAudio 上传测试音频到 COS
func TestCOSUploadAudio(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	// 创建 COS 客户端
	cosClient, err := storage.NewCOSClient(logger)
	if err != nil {
		t.Skipf("COS not configured: %v", err)
		return
	}

	// 读取转换后的 WAV 测试音频
	audioData, err := os.ReadFile("/Users/lwhhhhh/godev/gotest/workspace/demo/testdata/test.wav")
	require.NoError(t, err)

	// 上传到 COS
	ctx := context.Background()
	filename := "test-asr-demo.wav"

	audioURL, err := cosClient.UploadAudio(ctx, audioData, filename)
	require.NoError(t, err)
	require.NotEmpty(t, audioURL)

	t.Logf("✅ Audio uploaded successfully!")
	t.Logf("📎 URL: %s", audioURL)
	t.Logf("")
	t.Logf("🔧 Please add this to your .env file:")
	t.Logf("TEST_AUDIO_URL=%s", audioURL)
}

// TestCOSUploadImage 上传测试图片到 COS（用于 VLM 测试）
func TestCOSUploadImage(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	// 创建 COS 客户端
	cosClient, err := storage.NewCOSClient(logger)
	if err != nil {
		t.Skipf("COS not configured: %v", err)
		return
	}

	// 读取测试图片文件
	imageData, err := os.ReadFile("/Users/lwhhhhh/godev/gotest/workspace/input/2162a8793943946f14fcbac9f6de2cd0.jpg")
	if err != nil {
		t.Skipf("Test image file not found: %v", err)
		return
	}

	// 上传到 COS
	ctx := context.Background()
	imageURL, err := cosClient.UploadImage(ctx, imageData, "vlm/test-vlm.jpg")
	require.NoError(t, err)
	require.NotEmpty(t, imageURL)

	t.Logf("✅ Image uploaded successfully!")
	t.Logf("📎 URL: %s", imageURL)
	t.Logf("")
	t.Logf("🔧 Please add this to your .env file:")
	t.Logf("TEST_IMAGE_URL=%s", imageURL)
}
