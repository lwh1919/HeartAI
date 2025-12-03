package interfaces

import "context"

// VLMClientParams VLM 客户端初始化参数
type VLMClientParams struct {
	ReqCtx context.Context // 请求级上下文
	ReqID  string          // 请求 ID
	Prompt string          // VLM 分析提示词
}

// VLMResponse VLM 响应结构
type VLMResponse struct {
	Description string // 视觉理解描述
	Error       error  // 错误信息
}

// VLMClient 视觉大模型客户端接口
type VLMClient interface {
	// Init 初始化客户端（每个请求调用一次）
	Init(params VLMClientParams)

	// AnalyzeImage 分析图像并返回描述
	AnalyzeImage(imageDataUrl string) (VLMResponse, error)

	// ProviderName 返回 Provider 名称
	ProviderName() string
}
