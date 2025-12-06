package pipeline

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// AudioValidator 音频文件验证器
type AudioValidator struct {
	client *http.Client
	logger *slog.Logger
}

// NewAudioValidator 创建音频验证器
func NewAudioValidator(logger *slog.Logger) *AudioValidator {
	return &AudioValidator{
		client: &http.Client{
			Timeout: 10 * time.Second, // 验证请求超时时间
		},
		logger: logger,
	}
}

// ValidateAudioURL 检查音频文件是否合法
// 使用 HTTP HEAD 请求检查文件大小和类型，避免下载整个文件
func (v *AudioValidator) ValidateAudioURL(ctx context.Context, reqID string, audioURL string) error {
	// 1. 验证 URL 格式
	if !strings.HasPrefix(audioURL, "http://") && !strings.HasPrefix(audioURL, "https://") {
		return fmt.Errorf("无效的音频 URL: 必须以 http:// 或 https:// 开头")
	}

	// 2. 创建 HEAD 请求（不下载文件内容）
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, audioURL, nil)
	if err != nil {
		return fmt.Errorf("创建 HEAD 请求失败: %w", err)
	}

	// 3. 发送请求
	resp, err := v.client.Do(req)
	if err != nil {
		// 网络错误不阻断（可能是临时性问题），让 ASR API 自己判断
		v.logger.WarnContext(ctx, "无法验证音频文件（网络错误），继续处理",
			slog.String("req_id", reqID),
			slog.String("audio_url", audioURL),
			slog.String("error", err.Error()))
		return nil
	}
	defer resp.Body.Close()

	// 4. 检查 HTTP 状态码
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("音频文件不可访问 (HTTP %d)", resp.StatusCode)
	}

	// 5. 检查文件大小
	contentLength := resp.ContentLength
	if contentLength == 0 {
		v.logger.WarnContext(ctx, "音频文件大小为 0",
			slog.String("req_id", reqID),
			slog.String("audio_url", audioURL))
		return fmt.Errorf("音频文件为空（大小为 0 字节），请确保录音设备正常工作")
	}

	// 6. 检查文件是否过小（小于 1KB 可能是无效音频）
	const minAudioSize = 1024 // 1KB
	if contentLength > 0 && contentLength < minAudioSize {
		v.logger.WarnContext(ctx, "音频文件过小",
			slog.String("req_id", reqID),
			slog.String("audio_url", audioURL),
			slog.Int64("size", contentLength))
		return fmt.Errorf("音频文件过小（%d 字节），建议录音时长 > 0.5秒", contentLength)
	}

	// 7. 检查 Content-Type（可选，某些服务器可能不返回）
	contentType := resp.Header.Get("Content-Type")
	if contentType != "" && !strings.Contains(contentType, "audio") && !strings.Contains(contentType, "octet-stream") {
		v.logger.WarnContext(ctx, "音频文件类型可能不正确",
			slog.String("req_id", reqID),
			slog.String("audio_url", audioURL),
			slog.String("content_type", contentType))
		// 不阻断，可能是服务器配置问题
	}

	v.logger.InfoContext(ctx, "音频文件验证通过",
		slog.String("req_id", reqID),
		slog.Int64("size_bytes", contentLength),
		slog.String("content_type", contentType))

	return nil
}
