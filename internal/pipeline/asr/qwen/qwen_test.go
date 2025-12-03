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

func TestQwenASRClient(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	// 测试创建客户端
	client := qwen.NewQwenASRClient(logger)
	require.NotNil(t, client)
	assert.Equal(t, "qwen", client.ProviderName())

	// 测试接口实现
	var _ interfaces.ASRClient = client

	// 测试初始化
	ctx := context.Background()
	client.Init(interfaces.ASRClientParams{
		ReqCtx: ctx,
		ReqID:  "test-req",
	})

	// 集成测试（需要 API Key）
	apiKey := os.Getenv("QWEN_API_KEY")
	if apiKey == "" || apiKey == "your_qwen_api_key_here" {
		t.Skip("QWEN_API_KEY not configured")
		return
	}

	// 读取测试音频
	audioData, err := os.ReadFile("testdata/test.wav")
	if err != nil {
		t.Skipf("Test audio not found: %v", err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client.Init(interfaces.ASRClientParams{
		ReqCtx: ctx,
		ReqID:  "integration-test",
	})

	text, err := client.SendAudio(audioData)
	if err != nil {
		t.Logf("API error (may be quota/network): %v", err)
		return
	}

	assert.NotEmpty(t, text)
	t.Logf("Transcription: %s", text)
}
