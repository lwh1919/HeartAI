package interfaces

import "context"

// VLMResponse VLM 响应结构
type VLMResponse struct {
	Description string // 视觉理解描述
	Error       error  // 错误信息
}

// VLMClient 视觉大模型客户端接口（完全无状态）
// 每次调用传入 prompt，不保存任何业务状态
type VLMClient interface {
	// AnalyzeImage 分析图像（无状态调用）
	// ctx: 请求上下文
	// imageURL: 图像URL
	// prompt: 分析提示词（业务配置，每次传入）
	AnalyzeImage(
		ctx context.Context,
		imageURL string,
		prompt string,
	) (VLMResponse, error)

	// ProviderName 返回 Provider 名称
	ProviderName() string
}
