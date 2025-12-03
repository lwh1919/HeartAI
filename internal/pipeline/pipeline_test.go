package pipeline

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"demo/internal/config"
	"demo/internal/pipeline/asr"
	"demo/internal/pipeline/interfaces"
	"demo/internal/pipeline/llm"
	"demo/internal/pipeline/tts"
	"demo/internal/pipeline/vlm"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	// 加载 .env 文件
	_ = config.LoadEnvFile("../../.env")
}

// TestPipeline_RealIntegration 真实集成测试
func TestPipeline_RealIntegration(t *testing.T) {
	require.NotEmpty(t, os.Getenv("QWEN_API_KEY"), "QWEN_API_KEY required")
	require.NotEmpty(t, os.Getenv("DEEPSEEK_API_KEY"), "DEEPSEEK_API_KEY required")
	require.NotEmpty(t, os.Getenv("TEST_AUDIO_URL"), "TEST_AUDIO_URL required")
	require.NotEmpty(t, os.Getenv("TEST_IMAGE_URL"), "TEST_IMAGE_URL required")

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	// 创建真实的客户端（从环境变量读取 provider）
	asrClient, err := asr.NewASRClient(logger)
	require.NoError(t, err)

	llmClient, err := llm.NewLLMClient(logger)
	require.NoError(t, err)

	ttsClient, err := tts.NewTTSClient(logger)
	require.NoError(t, err)

	vlmClient, err := vlm.NewVLMClient(logger)
	require.NoError(t, err)

	// 创建 ConnectionContext
	connCtx := NewConnectionContext(
		context.Background(),
		"vlm-test-conn",
		logger,
		asrClient, llmClient, ttsClient, vlmClient,
	)
	defer connCtx.Cancel()

	// 初始化 TTS
	ttsClient.Init(interfaces.TTSClientParams{
		Ctx:   connCtx.Context(),
		ReqID: "integration-test-tts",
	})

	// 初始化 LLM
	llmClient.Init(interfaces.LLMClientParams{
		Ctx:          connCtx.Context(),
		SystemPrompt: "你是一个友好的AI助手，可以看到用户的图片。请用简短的中文回答。",
		ReqID:        "integration-test",
	})

	// 创建 Pipeline
	pipeline, err := NewPipeline(NewPipelineParams{
		Context:           context.Background(),
		ConnectionContext: connCtx,
		Logger:            logger,
		ReqID:             "vlm-test-req",
	})
	require.NoError(t, err)

	// 创建响应 channel
	responseChan := make(chan PipelineResponse, 50)

	// 获取测试资源 URL
	testAudioURL := os.Getenv("TEST_AUDIO_URL")
	testImageURL := os.Getenv("TEST_IMAGE_URL")

	t.Logf("🚀 Starting VLM integration test")
	t.Logf("   Audio: %s", testAudioURL)
	t.Logf("   Image: %s", testImageURL)

	// 启动 Pipeline（带图片）
	go pipeline.StartWithAudio(testAudioURL, testImageURL, responseChan)

	// 收集响应
	timeout := time.After(60 * time.Second)
	startTime := time.Now()

	for {
		select {
		case resp, ok := <-responseChan:
			if !ok {
				goto DONE
			}

			if resp.Error != nil {
				t.Logf("❌ Error: %v", resp.Error)
			} else {
				switch resp.ResponseType {
				case PipelineResponseTypeASRResult:
					t.Logf("✅ ASR: %s", resp.Text)
				case PipelineResponseTypeText:
					t.Logf("💬 LLM: %s", resp.Text)
				case PipelineResponseTypeAudio:
					t.Logf("🔊 Audio: %d bytes", len(resp.Audio))
				}
			}

		case <-timeout:
			t.Fatal("❌ Test timeout")
		}
	}

DONE:
	// 等待 VLM 完成（异步）
	t.Log("⏳ Waiting for VLM to complete asynchronously...")
	time.Sleep(15 * time.Second)

	// 验证 VLM 结果
	messages := llmClient.Messages()
	hasVLMContext := false
	var vlmContent string

	for _, msg := range messages {
		if msg.OfAssistant != nil && msg.OfAssistant.Content.OfString.Valid() {
			content := msg.OfAssistant.Content.OfString.Value
			if len(content) > 8 && content[:8] == "[Vision]" {
				hasVLMContext = true
				vlmContent = content
				break
			}
		}
	}

	assert.True(t, hasVLMContext, "VLM should add vision context to messages")
	if hasVLMContext {
		t.Logf("👁️  VLM Context: %s", vlmContent)
	}

	t.Logf("⏱️  Total time: %v", time.Since(startTime))
	t.Log("✅ VLM integration test passed!")
}
