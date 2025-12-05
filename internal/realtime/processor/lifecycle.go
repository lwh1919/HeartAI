package processor

import (
	"context"
	"fmt"
	"log/slog"

	"demo/internal/pipeline"
	"demo/internal/realtime/common"
)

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
		Context:   reqCtx,
		ReqID:     reqID,
		ASRClient: p.handler.GetASRClient(),
		LLMClient: p.handler.GetLLMClient(),
		TTSClient: p.handler.GetTTSClient(),
		VLMClient: p.handler.GetVLMClient(),
		Logger:    p.logger,
	})
	if err != nil {
		return fmt.Errorf("failed to create pipeline: %w", err)
	}

	p.currentPipeline = pipelineInstance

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

	// 安全关闭响应 channel
	// 由 Processor 负责关闭 channel（所有权清晰：谁创建谁关闭）
	if p.pipelineResponseCh != nil {
		// 使用 defer + recover 防止 panic（虽然理论上不应该发生）
		func() {
			defer func() {
				if r := recover(); r != nil {
					p.logger.WarnContext(ctx.Context(), "Channel already closed during cleanup",
						"panic", r)
				}
			}()
			close(p.pipelineResponseCh)
		}()
		p.pipelineResponseCh = nil
	}

	// 清理 Pipeline 实例
	p.currentPipeline = nil
	p.processingCtx = nil
	p.currentImageURL = ""

	p.logger.InfoContext(ctx.Context(), "Pipeline cleaned up")
}
