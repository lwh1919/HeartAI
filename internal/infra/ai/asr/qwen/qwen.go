package qwen

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"demo/pkg/config"

	"demo/internal/infra/ai/asr"
	"demo/internal/infra/ai/interfaces"
)

// QwenASRClient Qwen ASR 客户端（完全无状态，并发安全）
type QwenASRClient struct {
	apiURL string
	apiKey string
	model  string
	prompt string // ASR 提示词，用于上下文增强
	logger *slog.Logger
	client *http.Client
}

// NewQwenASRClient 创建 Qwen ASR 客户端（从环境变量读取配置）
// 客户端实例可以被多个请求并发复用
// 使用统一的 config 包读取环境变量
func NewQwenASRClient(logger *slog.Logger) *QwenASRClient {
	// asr一般不用配置提示词，目前预留提示词，后续可以通过依赖注入提示词
	prompt := config.DefaultASRPrompt // 使用默认提示词

	logger.Info("Creating QwenASRClient",
		slog.String("api_url", config.GetEnv("QWEN_ASR_API_URL", "https://dashscope.aliyuncs.com/api/v1/services/aigc/multimodal-generation/generation")),
		slog.String("model", config.GetEnv("QWEN_ASR_MODEL", "qwen3-asr-flash")),
		slog.String("prompt", prompt))

	return &QwenASRClient{
		apiURL: config.GetEnv("QWEN_ASR_API_URL", "https://dashscope.aliyuncs.com/api/v1/services/aigc/multimodal-generation/generation"),
		apiKey: config.GetEnv("QWEN_API_KEY", ""),
		model:  config.GetEnv("QWEN_ASR_MODEL", "qwen3-asr-flash"),
		prompt: prompt,
		logger: logger,
		client: &http.Client{Timeout: 180 * time.Second},
	}
}

// SendAudio 发送音频 URL 进行识别（并发安全）
func (c *QwenASRClient) SendAudio(ctx context.Context, reqID string, audioURL string) (string, error) {
	c.logger.Info("Starting ASR transcription",
		slog.String("req_id", reqID),
		slog.String("audio_url", audioURL))

	startTime := time.Now()

	// 验证 URL
	if !strings.HasPrefix(audioURL, "http://") && !strings.HasPrefix(audioURL, "https://") {
		return "", fmt.Errorf("invalid audio URL: must start with http:// or https://")
	}

	// 1. 构造 API 请求
	reqBody, err := c.buildRequest(audioURL)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}

	// 2. 发送 HTTP 请求
	resp, err := c.sendHTTPRequest(ctx, reqID, reqBody)
	if err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}

	// 3. 解析响应
	text, err := c.parseResponse(ctx, reqID, audioURL, resp)
	if err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}

	c.logger.Info("ASR completed",
		slog.String("req_id", reqID),
		slog.Duration("duration", time.Since(startTime)),
		slog.String("text", text))

	return text, nil
}

// buildRequest 构造 API 请求体
// 参考 backend-ng: 使用 system 消息提供上下文增强
func (c *QwenASRClient) buildRequest(audioURL string) ([]byte, error) {
	// ✅ 构造消息列表，使用 system 消息提供上下文增强
	// 参考 backend-ng/internal/pipeline/asr/openai/openai.go:SendAudio
	messages := []asrMessage{
		// System 消息：提供 ASR 上下文提示
		{
			Role: "system",
			Content: []asrContent{
				{Text: c.prompt},
			},
		},
		// User 消息：音频 URL
		{
			Role: "user",
			Content: []asrContent{
				{Audio: audioURL},
			},
		},
	}

	reqBody := asrRequest{
		Model: c.model,
		Input: asrInput{
			Messages: messages,
		},
		Parameters: &asrParameters{
			ASROptions: &asrOptions{
				EnableITN: false, // 关闭逆文本归一化
			},
		},
	}

	return json.Marshal(reqBody)
}

// sendHTTPRequest 发送 HTTP 请求
func (c *QwenASRClient) sendHTTPRequest(ctx context.Context, reqID string, reqBody []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", c.apiURL, bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("X-DashScope-SSE", "disable")

	c.logger.Debug("Sending ASR request",
		slog.String("req_id", reqID),
		slog.String("url", c.apiURL),
		slog.String("model", c.model))

	return c.client.Do(req)
}

// parseResponse 解析 API 响应
func (c *QwenASRClient) parseResponse(ctx context.Context, reqID string, audioURL string, resp *http.Response) (string, error) {
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		c.logger.Error("ASR API error",
			slog.String("req_id", reqID),
			slog.Int("status", resp.StatusCode),
			slog.String("response", string(respBody)))
		return "", fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(respBody))
	}

	var asrResp asrResponse
	if err := json.Unmarshal(respBody, &asrResp); err != nil {
		return "", fmt.Errorf("unmarshal response: %w", err)
	}

	if len(asrResp.Output.Choices) == 0 || len(asrResp.Output.Choices[0].Message.Content) == 0 {
		c.logger.WarnContext(ctx, "ASR returned empty transcription (audio might be too short or silent)",
			slog.String("req_id", reqID),
			slog.String("audio_url", audioURL))
		return "", fmt.Errorf("无法识别音频内容，请确保：1) 音频不为空 2) 音频包含清晰的人声 3) 音频时长足够（建议 > 0.5秒）")
	}

	return asrResp.Output.Choices[0].Message.Content[0].Text, nil
}

// ProviderName 返回 Provider 名称（返回配置的模型名）
func (c *QwenASRClient) ProviderName() string {
	if c.model != "" {
		return c.model
	}
	return "qwen"
}

// ASR 请求/响应结构
type asrRequest struct {
	Model      string         `json:"model"`
	Input      asrInput       `json:"input"`
	Parameters *asrParameters `json:"parameters,omitempty"`
}

type asrInput struct {
	Messages []asrMessage `json:"messages"`
}

type asrMessage struct {
	Role    string       `json:"role"`
	Content []asrContent `json:"content"`
}

type asrContent struct {
	Audio string `json:"audio,omitempty"`
	Text  string `json:"text,omitempty"`
}

type asrParameters struct {
	ASROptions *asrOptions `json:"asr_options,omitempty"`
}

type asrOptions struct {
	EnableITN bool `json:"enable_itn"` // 逆文本归一化（数字/日期格式化）
}

type asrResponse struct {
	Output struct {
		Choices []struct {
			Message struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	} `json:"output"`
	RequestID string `json:"request_id"`
}

func RegisterTo(registry *asr.Registry) {
	registry.MustRegister("qwen", func(logger *slog.Logger) (interfaces.ASRClient, error) {
		return NewQwenASRClient(logger), nil
	})
}
