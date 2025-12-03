package qwen

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"demo/internal/pipeline/interfaces"
)

// QwenASRClient Qwen ASR 客户端
type QwenASRClient struct {
	apiURL string
	apiKey string
	model  string
	logger *slog.Logger
	client *http.Client

	// 请求级状态
	reqCtx context.Context
	reqID  string
}

// NewQwenASRClient 创建 Qwen ASR 客户端（从环境变量读取配置）
func NewQwenASRClient(logger *slog.Logger) *QwenASRClient {
	apiURL := os.Getenv("QWEN_ASR_URL")
	if apiURL == "" {
		apiURL = "https://dashscope.aliyuncs.com/api/v1/services/aigc/multimodal-generation/generation"
	}

	return &QwenASRClient{
		apiURL: apiURL,
		apiKey: os.Getenv("QWEN_API_KEY"),
		model:  os.Getenv("QWEN_ASR_MODEL"),
		logger: logger,
		client: &http.Client{Timeout: 60 * time.Second},
	}
}

// Init 初始化客户端
func (c *QwenASRClient) Init(params interfaces.ASRClientParams) {
	c.reqCtx = params.ReqCtx
	c.reqID = params.ReqID
}

// ASR 请求/响应结构
type asrRequest struct {
	Model string   `json:"model"`
	Input asrInput `json:"input"`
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

// SendAudio 发送音频进行识别
func (c *QwenASRClient) SendAudio(audio []byte) (string, error) {
	c.logger.Info("Starting ASR transcription",
		slog.String("req_id", c.reqID),
		slog.Int("audio_size", len(audio)))
	startTime := time.Now()

	// 将音频转为 base64
	audioBase64 := fmt.Sprintf("data:audio/webm;base64,%s",
		base64.StdEncoding.EncodeToString(audio))

	// 构造请求
	reqBody := asrRequest{
		Model: c.model,
		Input: asrInput{
			Messages: []asrMessage{
				{
					Role: "user",
					Content: []asrContent{
						{Audio: audioBase64},
						{Text: "请将这段音频转换为文字，只返回识别的文字内容，不要有其他解释。"},
					},
				},
			},
		},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	// 创建 HTTP 请求
	req, err := http.NewRequestWithContext(c.reqCtx, "POST", c.apiURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	// 发送请求
	resp, err := c.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		c.logger.Error("ASR API error",
			slog.String("req_id", c.reqID),
			slog.Int("status", resp.StatusCode),
			slog.String("response", string(respBody)))
		return "", fmt.Errorf("API returned status %d", resp.StatusCode)
	}

	// 解析响应
	var asrResp asrResponse
	if err := json.Unmarshal(respBody, &asrResp); err != nil {
		return "", fmt.Errorf("unmarshal response: %w", err)
	}

	if len(asrResp.Output.Choices) == 0 || len(asrResp.Output.Choices[0].Message.Content) == 0 {
		return "", fmt.Errorf("no transcription result")
	}

	text := asrResp.Output.Choices[0].Message.Content[0].Text
	c.logger.Info("ASR completed",
		slog.String("req_id", c.reqID),
		slog.Duration("duration", time.Since(startTime)),
		slog.String("text", text))

	return text, nil
}

// ProviderName 返回 Provider 名称
func (c *QwenASRClient) ProviderName() string {
	return "qwen"
}
