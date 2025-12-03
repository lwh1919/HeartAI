package interfaces

import "context"

// VLMProvider 视觉理解接口
type VLMProvider interface {
	// AnalyzeImage 分析图像内容
	// imageData: 图像的二进制数据（JPEG/PNG）
	// 返回: 视觉理解结果（场景描述、物体识别等）
	AnalyzeImage(ctx context.Context, imageData []byte) (string, error)

	// AnalyzeImageAsync 异步分析图像
	// 立即返回，结果通过 channel 异步发送
	// 这样不会阻塞主对话流程
	AnalyzeImageAsync(ctx context.Context, imageData []byte) <-chan VLMResult
}

// VLMResult VLM 异步分析结果
type VLMResult struct {
	Description string // 视觉描述
	Error       error  // 错误信息
}
