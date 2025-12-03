package doubao_test

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"demo/internal/config"
	"demo/internal/pipeline/interfaces"
	"demo/internal/pipeline/tts"
	"demo/internal/pipeline/tts/doubao"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	// 加载 .env 文件
	_ = config.LoadEnvFile("../../../../.env")
}

// TestDoubaoTTSClient_Synthesize 测试完整的 TTS 流程：连接 -> 发送文本 -> 接收音频
func TestDoubaoTTSClient_Synthesize(t *testing.T) {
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
		t.Skip("DOUBAO credentials not configured")
		return
	}

	// 创建 TTS 客户端
	client, err := tts.NewTTSClientFromProvider(tts.NewTTSClientFromProviderParams{
		ProviderType: "doubao",
		Logger:       logger,
	})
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
			// Channel 被关闭但没有收到 true，说明连接失败
			// 等待错误消息
			select {
			case resp := <-responseChan:
				t.Fatalf("Connection failed: %v", resp.Error)
			case <-time.After(2 * time.Second):
				t.Fatal("Connection failed without error message")
			}
		}
		logger.Info("✅ Connected to Doubao TTS")
	case <-time.After(10 * time.Second):
		t.Fatal("Connection timeout")
	}

	// 发送文本进行合成
	testText := "你好，这是一个语音合成测试。"
	err = client.SendText(testText)
	require.NoError(t, err)
	logger.Info("📤 Sent text", slog.String("text", testText))

	// 立即发送结束信号（告诉服务器不会再发送更多文本）
	err = client.Finish()
	require.NoError(t, err)
	logger.Info("📤 Sent finish signal")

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
				logger.Info("🔊 Received audio chunk",
					slog.Int("chunk", audioChunks),
					slog.Int("size", len(resp.Audio)))
			}

			if resp.IsLast {
				logger.Info("✅ TTS synthesis completed",
					slog.Int("total_audio_bytes", totalAudioBytes),
					slog.Int("chunks", audioChunks))

				// 验证接收到了音频数据
				assert.Greater(t, totalAudioBytes, 0, "Should receive audio data")
				assert.Greater(t, audioChunks, 0, "Should receive at least one audio chunk")

				t.Logf("✅ Synthesized audio: %d bytes in %d chunks", totalAudioBytes, audioChunks)
				return
			}

		case <-timeout:
			t.Fatal("Timeout waiting for audio response")
		}
	}
}

// TestDoubaoTTSClient_InterfaceImplementation 测试接口实现（编译时检查）
func TestDoubaoTTSClient_InterfaceImplementation(t *testing.T) {
	client := doubao.NewDoubaoTTSClient()

	// 编译时接口检查
	var _ interfaces.BaseTTSClient = client
}
