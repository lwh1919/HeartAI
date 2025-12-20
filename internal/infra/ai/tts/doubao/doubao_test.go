package doubao_test

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"demo/internal/infra/ai/interfaces"
	"demo/internal/infra/ai/tts"
	"demo/internal/infra/ai/tts/doubao"
	"demo/internal/infra/ai/tts/mock"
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

// TestDoubaoTTSClient_Integration_Synthesize 集成测试：完整语音合成流程
//
// 运行方式：
//
//	go test -v -run=Integration            # 只运行集成测试
//	go test -v -short                      # 跳过集成测试
func TestDoubaoTTSClient_Integration_Synthesize(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))

	// 检查配置
	appKey := os.Getenv("DOUBAO_APP_KEY")
	apiKey := os.Getenv("DOUBAO_API_KEY")
	speaker := os.Getenv("DOUBAO_SPEAKER")

	if appKey == "" || appKey == "your_doubao_app_key_here" ||
		apiKey == "" || apiKey == "your_doubao_api_key_here" ||
		speaker == "" {
		t.Fatalf("DOUBAO credentials not configured")
	}

	// 创建注册表并注册
	registry := tts.NewRegistry()
	mock.RegisterTo(registry)
	doubao.RegisterTo(registry)

	// 使用注册表创建客户端
	t.Setenv("TTS_PROVIDER", "doubao")
	client, err := tts.Create(registry, logger)
	require.NoError(t, err)
	require.NotNil(t, client)

	// 初始化
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client.Init(interfaces.TTSClientParams{
		Ctx:   ctx,
		ReqID: "test-tts-synthesize",
	})

	// 准备接收响应
	responseChan := make(chan interfaces.TTSResponse, 10)
	readyChan := make(chan bool, 1)

	// 连接到 TTS 服务
	go client.Connect(responseChan, readyChan)

	// 等待连接就绪
	select {
	case isReady, ok := <-readyChan:
		if !ok || !isReady {
			select {
			case resp := <-responseChan:
				t.Fatalf("Connection failed: %v", resp.Error)
			case <-time.After(2 * time.Second):
				t.Fatal("Connection failed without error message")
			}
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Connection timeout")
	}

	// 发送文本进行合成
	testText := "你好，这是一个语音合成测试。"
	err = client.SendText(testText)
	require.NoError(t, err)

	// 发送结束信号
	err = client.Finish()
	require.NoError(t, err)

	// 接收音频数据
	var totalAudioBytes int
	var audioChunks int
	timeout := time.After(15 * time.Second)

	for {
		select {
		case resp, ok := <-responseChan:
			if !ok {
				t.Fatal("Response channel closed unexpectedly")
			}

			if resp.Error != nil {
				t.Fatalf("TTS error: %v", resp.Error)
			}

			if len(resp.Audio) > 0 {
				totalAudioBytes += len(resp.Audio)
				audioChunks++
			}

			if resp.IsLast {
				// 验证接收到了音频数据
				assert.Greater(t, totalAudioBytes, 0, "should receive audio data")
				assert.Greater(t, audioChunks, 0, "should receive at least one audio chunk")

				t.Logf("✅ Synthesized audio: %d bytes in %d chunks", totalAudioBytes, audioChunks)
				return
			}

		case <-timeout:
			t.Fatal("Timeout waiting for audio response")
		}
	}
}
