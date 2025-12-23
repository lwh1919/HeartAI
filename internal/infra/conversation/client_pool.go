package conversation

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"demo/internal/infra/ai"
	"demo/internal/infra/ai/interfaces"

	"github.com/google/uuid"
)

// ClientPool AI 客户端池（基建层）
// 职责：管理连接级技术资源（AI 客户端、goroutines）
// 生命周期：由 Processor 管理，与 WebSocket 连接绑定
// 设计原则：Processor 是所有者，负责创建和清理
type ClientPool struct {
	// AI 客户端（连接级复用，不是每次 Turn 都创建）
	asrClient interfaces.ASRClient
	llmClient interfaces.LLMClient
	ttsClient interfaces.TTSClient
	vlmClient interfaces.VLMClient

	// 并发控制
	wg         sync.WaitGroup
	ctx        context.Context
	cancelFunc context.CancelFunc
	closed     atomic.Bool

	logger *slog.Logger
}

// NewClientPool 创建客户端池
// 生命周期不再绑定业务对象，由协议层管理
func NewClientPool(
	parentCtx context.Context,
	aiConfig AIConfigParams,
	aiFactory *ai.Factory,
	logger *slog.Logger,
) (*ClientPool, error) {
	ctx, cancel := context.WithCancel(parentCtx)

	// 创建 ASR 客户端
	asrClient, err := aiFactory.CreateASR(aiConfig.EarConfig)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("create ASR client: %w", err)
	}

	// 创建 LLM 客户端（无状态，无需初始化）
	llmClient, err := aiFactory.CreateLLM(aiConfig.BrainConfig)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("create LLM client: %w", err)
	}

	// 创建 TTS 客户端
	ttsClient, err := aiFactory.CreateTTS(aiConfig.VoiceConfig)
	if err != nil {
		cancel()
		return nil, fmt.Errorf("create TTS client: %w", err)
	}

	// 初始化 TTS 客户端（保留：需要维护 WebSocket 连接状态）
	// 使用随机 UUID（技术层面的标识）
	ttsSessionID := uuid.New().String()
	ttsClient.Init(interfaces.TTSClientParams{
		Ctx:   ctx,
		ReqID: ttsSessionID,
	})

	// 创建 VLM 客户端（可选，无状态，无需初始化）
	vlmClient, err := aiFactory.CreateVLM(aiConfig.EyeConfig)
	if err != nil {
		logger.Warn("Failed to create VLM client, continuing without VLM", slog.String("error", err.Error()))
		vlmClient = nil
	}

	return &ClientPool{
		asrClient:  asrClient,
		llmClient:  llmClient,
		ttsClient:  ttsClient,
		vlmClient:  vlmClient,
		ctx:        ctx,
		cancelFunc: cancel,
		logger:     logger,
	}, nil
}

// GetAIClients 获取 AI 客户端（内部使用）
// 供 ConversationEngine 调用
func (cp *ClientPool) GetAIClients() (
	interfaces.ASRClient,
	interfaces.LLMClient,
	interfaces.TTSClient,
	interfaces.VLMClient,
) {
	return cp.asrClient, cp.llmClient, cp.ttsClient, cp.vlmClient
}

// Context 返回会话级 context
func (cp *ClientPool) Context() context.Context {
	return cp.ctx
}

// WaitGroupAdd 添加 goroutine 计数
func (cp *ClientPool) WaitGroupAdd() {
	cp.wg.Add(1)
}

// WaitGroupDone 标记 goroutine 完成
func (cp *ClientPool) WaitGroupDone() {
	cp.wg.Done()
}

// Close 清理资源
// 1. 取消 context
// 2. 等待所有 goroutines 完成（带超时保护）
// 3. 清理 AI 客户端资源
func (cp *ClientPool) Close() error {
	// 防止重复关闭
	if cp.closed.Swap(true) {
		return errors.New("client pool already closed")
	}

	cp.logger.Info("Closing client pool")

	// 1. 取消 context（停止所有 goroutines）
	cp.cancelFunc()

	// 2. 等待所有 goroutines 完成，带超时保护（1秒）
	ch := make(chan struct{})
	var wgErr error

	go func() {
		defer close(ch)
		cp.wg.Wait()
	}()

	select {
	case <-ch:
		// 所有 goroutines 正常完成
		cp.logger.Info("All client pool goroutines completed")
		wgErr = nil
	case <-time.After(time.Second * 1):
		// 超时，部分 goroutines 可能未完成
		cp.logger.Warn("Timeout while waiting for client pool goroutines to finish")
		wgErr = errors.New("timeout while waiting for client pool to finish")
	}

	// 3. 清理 AI 客户端资源（如果需要）
	// 目前 AI 客户端没有显式的 Close 方法，context 取消后会自动清理

	return wgErr
}
