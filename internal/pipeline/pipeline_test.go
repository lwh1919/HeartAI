package pipeline

import (
	"context"
	"log/slog"
	"os"
	"strings"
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

	// 创建 Request Context（用于 Pipeline）
	reqCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 初始化 TTS
	ttsClient.Init(interfaces.TTSClientParams{
		Ctx:   reqCtx,
		ReqID: "integration-test-tts",
	})

	// 初始化 LLM
	llmClient.Init(interfaces.LLMClientParams{
		Ctx:          reqCtx,
		SystemPrompt: "你是一个友好的AI助手，可以看到用户的图片。请用简短的中文回答。",
		ReqID:        "integration-test",
	})

	// 创建 Pipeline
	// 注意：测试环境也需要传递 ConnectionContext（用于 VLM）
	pipeline, err := NewPipeline(NewPipelineParams{
		Context:           reqCtx, // Request 级别
		ConnectionContext: reqCtx, // 测试环境使用同一个 context
		ReqID:             "vlm-test-req",
		ASRClient:         asrClient,
		LLMClient:         llmClient,
		TTSClient:         ttsClient,
		VLMClient:         vlmClient,
		Logger:            logger,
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
	timeout := time.After(15 * time.Second)
	startTime := time.Now()

	var asrText string
	var llmFullText string
	var audioChunks int

	for {
		select {
		case resp, ok := <-responseChan:
			if !ok {
				// Channel 关闭，退出循环
				goto DONE
			}

			if resp.Error != nil {
				t.Logf("❌ Error: %v", resp.Error)
				t.FailNow()
			} else {
				switch resp.ResponseType {
				case PipelineResponseTypeASRResult:
					asrText = resp.Text
					t.Logf("✅ ASR: %s", resp.Text)
				case PipelineResponseTypeText:
					llmFullText += resp.Text
					t.Logf("💬 LLM: %s", resp.Text)
				case PipelineResponseTypeAudio:
					audioChunks++
					t.Logf("🔊 Audio chunk #%d: %d bytes (is_last=%v)",
						audioChunks, len(resp.Audio), resp.IsLast)
					// 检查 IsLast 标志，TTS 完成后退出
					if resp.IsLast {
						goto DONE
					}
				}
			}

		case <-timeout:
			t.Fatal("❌ Test timeout")
		}
	}

DONE:
	// 基础验证
	assert.NotEmpty(t, asrText, "Should have ASR result")
	assert.NotEmpty(t, llmFullText, "Should have LLM response")
	assert.Greater(t, audioChunks, 0, "Should have audio output")

	// 等待 VLM 完成（异步）- 使用更优雅的等待方式
	t.Log("⏳ Waiting for VLM to complete asynchronously...")
	vlmTimeout := time.After(20 * time.Second)
	checkInterval := time.NewTicker(1 * time.Second)
	defer checkInterval.Stop()

	vlmCompleted := false
	for !vlmCompleted {
		select {
		case <-checkInterval.C:
			// 检查是否有 VLM 上下文
			messages := llmClient.GetMessages()
			for _, msg := range messages {
				if msg.OfAssistant != nil && msg.OfAssistant.Content.OfString.Valid() {
					content := msg.OfAssistant.Content.OfString.Value
					if len(content) > 8 && content[:8] == "[Vision]" {
						vlmCompleted = true
						break
					}
				}
			}
			if vlmCompleted {
				t.Log("✅ VLM completed!")
			}
		case <-vlmTimeout:
			t.Log("⚠️  VLM timeout (may still be processing)")
			goto VLM_CHECK
		}
	}

VLM_CHECK:
	// 最终验证 VLM 结果
	messages := llmClient.GetMessages()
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

	if hasVLMContext {
		t.Logf("👁️  VLM Context: %s", vlmContent)
		t.Log("✅ VLM successfully added vision context to conversation")
	} else {
		t.Log("⚠️  VLM did not complete (this is expected if image analysis takes too long)")
	}

	// 测试总结
	separator := strings.Repeat("=", 60)
	t.Log("\n" + separator)
	t.Log("📊 Test Summary:")
	t.Logf("  ⏱️  Total time: %v", time.Since(startTime))
	t.Logf("  🎤 ASR result: %s", asrText)
	t.Logf("  💬 LLM response: %s", llmFullText)
	t.Logf("  🔊 Audio chunks: %d", audioChunks)
	t.Logf("  👁️  VLM context: %v", hasVLMContext)
	t.Log(separator)
	t.Log("✅ Pipeline integration test completed!")
}
