package processor

import (
	"context"
	"fmt"
	"log/slog"

	"demo/internal/pipeline"
	"demo/internal/realtime/common"

	"github.com/openai/openai-go"
)

// ========================================
// Pipeline 生命周期管理
// 负责 Pipeline 的初始化、清理和启动
// 参考 backend-ng/internal/realtime/servers/pipeline/request.go
// ========================================

// pipelineInit 初始化 Pipeline（创建 Request Context 和 Pipeline 实例）
// 生命周期：单个 reqId 开始
// 线程安全：内部持有锁，调用方无需加锁
func (p *PipelineMessageProcessor) pipelineInit(ctx *common.ConnectionContext, reqID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	// 创建 Request Context
	reqCtx, cancel := context.WithCancel(ctx.Context())
	p.processingCtx = reqCtx
	p.cancelPipeline = cancel

	// 创建响应 channel
	p.pipelineResponseCh = make(chan pipeline.PipelineResponse, 50)

	// 创建 Pipeline 实例
	pipelineInstance, err := pipeline.NewPipeline(pipeline.NewPipelineParams{
		Context:           reqCtx,        // Request 级别 context
		ConnectionContext: ctx.Context(), // Connection 级别 context（用于 VLM）
		ReqID:             reqID,
		ASRClient:         p.handler.GetASRClient(),
		LLMClient:         p.handler.GetLLMClient(),
		TTSClient:         p.handler.GetTTSClient(),
		VLMClient:         p.handler.GetVLMClient(),
		ConfigClient:      p.handler.GetConfigClient(), // 配置客户端
		Logger:            p.logger,
	})
	if err != nil {
		return fmt.Errorf("failed to create pipeline: %w", err)
	}

	p.currentPipeline = pipelineInstance
	p.currentReqID = reqID

	p.logger.InfoContext(ctx.Context(), "Pipeline initialized",
		slog.String("req_id", reqID))

	return nil
}

// pipelineCleanup 清理 Pipeline（取消 Request Context 和清理资源）
// 生命周期：单个 reqId 结束
// 线程安全：内部持有锁，调用方无需加锁
func (p *PipelineMessageProcessor) pipelineCleanup(ctx *common.ConnectionContext) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.logger.InfoContext(ctx.Context(), "Cleaning up pipeline")

	// 取消 Request Context（会让 Pipeline 的 goroutine 退出）
	if p.cancelPipeline != nil {
		p.cancelPipeline()
		p.cancelPipeline = nil
	}

	// 清理响应 channel
	// 参考 backend-ng: 不手动关闭 channel，依赖 Context 取消和 GC 回收
	// backend-ng/internal/realtime/servers/pipeline/request.go:314-363
	// 说明：channel 在最后一个引用消失后会被 GC 自动回收，无需手动关闭
	// 手动关闭可能导致多个 goroutine 竞争关闭，产生 panic
	p.pipelineResponseCh = nil

	// 清理 Pipeline 实例
	p.currentPipeline = nil
	p.processingCtx = nil
	p.currentImageURL = ""
	p.currentReqID = ""

	p.logger.InfoContext(ctx.Context(), "Pipeline cleaned up")
}

// pipelineStartAudio 启动音频处理 Pipeline
// 生命周期：每个音频请求调用一次
// 线程安全：读取共享字段使用 RLock
func (p *PipelineMessageProcessor) pipelineStartAudio(ctx *common.ConnectionContext, audioURL string, imageURL string) {
	p.mu.RLock()
	pipelineInstance := p.currentPipeline
	responseCh := p.pipelineResponseCh
	p.mu.RUnlock()

	if pipelineInstance == nil || responseCh == nil {
		p.logger.ErrorContext(ctx.Context(), "Pipeline not initialized")
		return
	}

	pipelineInstance.StartWithAudio(audioURL, imageURL, responseCh)
}

// pipelineStartText 启动文本处理 Pipeline
// 生命周期：每个文本请求调用一次
// 线程安全：读取共享字段使用 RLock
func (p *PipelineMessageProcessor) pipelineStartText(ctx *common.ConnectionContext, message openai.ChatCompletionMessageParamUnion, imageURL string) {
	p.mu.RLock()
	pipelineInstance := p.currentPipeline
	responseCh := p.pipelineResponseCh
	p.mu.RUnlock()

	if pipelineInstance == nil || responseCh == nil {
		p.logger.ErrorContext(ctx.Context(), "Pipeline not initialized")
		return
	}

	pipelineInstance.StartWithText(message, imageURL, responseCh)
}
