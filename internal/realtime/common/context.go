package common

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"demo/internal/pipeline/interfaces"
	"demo/internal/websocket"
)

// Reportable 可报告的事件接口
// 用于从 goroutine 安全地向主消息循环报告错误和事件
type Reportable interface {
	ReportType() string
}

// ReportError 错误事件
// 当 Pipeline 或其他处理器发生错误时报告
type ReportError struct {
	Error error
}

func (r *ReportError) ReportType() string {
	return "error"
}

// ReportClose 连接关闭事件
// 当 WebSocket 连接关闭时报告
type ReportClose struct {
	Error error
}

func (r *ReportClose) ReportType() string {
	return "close"
}

// RequestContext 请求级上下文（单个 reqId 生命周期）
type RequestContext struct {
	ConnectionCtx *ConnectionContext
	ctx           context.Context
	cancelFunc    context.CancelFunc
}

// NewRequestContext 创建请求上下文
func NewRequestContext(connCtx *ConnectionContext) *RequestContext {
	reqCtx, cancel := context.WithCancel(connCtx.Context())

	return &RequestContext{
		ConnectionCtx: connCtx,
		ctx:           reqCtx,
		cancelFunc:    cancel,
	}
}

// Context 返回请求级 context
func (r *RequestContext) Context() context.Context {
	return r.ctx
}

// Cancel 取消请求
func (r *RequestContext) Cancel() {
	r.cancelFunc()
}

// ConnectionContext 连接级上下文（整个 WebSocket 连接生命周期）
// 管理 goroutine 生命周期和事件报告
type ConnectionContext struct {
	WsConn *websocket.Connection // WebSocket 连接

	// AI Clients（连接级复用）
	asrClient interfaces.ASRClient
	llmClient interfaces.LLMClient
	ttsClient interfaces.TTSClient
	vlmClient interfaces.VLMClient

	reportChan chan Reportable
	ctx        context.Context
	cancelFunc context.CancelFunc
	cancelled  bool
	cancelMu   sync.Mutex
	wg         sync.WaitGroup // 使用 sync.WaitGroup 跟踪 goroutine（参考 backend-ng）

	logger *slog.Logger
}

// NewConnectionContext 创建连接上下文
func NewConnectionContext(
	ctx context.Context,
	conn *websocket.Connection,
	logger *slog.Logger,
) *ConnectionContext {
	connCtx, cancel := context.WithCancel(ctx)

	return &ConnectionContext{
		WsConn:     conn,
		reportChan: make(chan Reportable, 10),
		ctx:        connCtx,
		cancelFunc: cancel,
		cancelled:  false,
		logger:     logger.With(slog.String("conn_id", conn.GetID())),
	}
}

// Context 返回连接级 context
func (c *ConnectionContext) Context() context.Context {
	return c.ctx
}

// GetConnID 获取连接 ID
func (c *ConnectionContext) GetConnID() string {
	return c.WsConn.GetID()
}

// SetClients 设置 AI Clients（由 ConnectionHandler 调用）
func (c *ConnectionContext) SetClients(
	asr interfaces.ASRClient,
	llm interfaces.LLMClient,
	tts interfaces.TTSClient,
	vlm interfaces.VLMClient,
) {
	c.asrClient = asr
	c.llmClient = llm
	c.ttsClient = tts
	c.vlmClient = vlm
}

// GetASR 获取 ASR 客户端
func (c *ConnectionContext) GetASR() interfaces.ASRClient {
	return c.asrClient
}

// GetLLM 获取 LLM 客户端
func (c *ConnectionContext) GetLLM() interfaces.LLMClient {
	return c.llmClient
}

// GetTTS 获取 TTS 客户端
func (c *ConnectionContext) GetTTS() interfaces.TTSClient {
	return c.ttsClient
}

// GetVLM 获取 VLM 客户端
func (c *ConnectionContext) GetVLM() interfaces.VLMClient {
	return c.vlmClient
}

// Cancel 取消连接上下文并等待所有 goroutine 完成（带超时保护）
// 参考 backend-ng/internal/realtime/common/context.go:91-126
func (c *ConnectionContext) Cancel() error {
	c.cancelMu.Lock()
	if c.cancelled {
		c.cancelMu.Unlock()
		return errors.New("connection context already cancelled")
	}
	c.cancelled = true
	c.cancelMu.Unlock()

	c.logger.Info("Cancelling connection context")

	// 1. 取消 context（停止所有 goroutine）
	c.cancelFunc()

	// 2. 等待所有 goroutine 完成，带超时保护（1秒）
	// 参考 backend-ng: 使用 channel + select 实现超时等待
	ch := make(chan struct{})
	var wgErr error

	go func() {
		defer close(ch)
		c.wg.Wait()
	}()

	select {
	case <-ch:
		// 所有 goroutine 正常完成
		c.logger.Info("All goroutines completed")
		wgErr = nil
	case <-time.After(time.Second * 1):
		// 超时，部分 goroutine 可能未完成
		c.logger.Warn("Timeout while waiting for goroutines to finish")
		wgErr = errors.New("timeout while waiting for connection context to finish")
	}

	// 3. 关闭 WebSocket 连接
	// 注意：如果客户端已主动关闭，Close() 会返回 "websocket: close sent" 错误
	// 这是正常的，不记录日志，静默返回错误（参考 backend-ng）
	if err := c.WsConn.Close(); err != nil {
		return errors.Join(err, wgErr)
	}

	return wgErr
}

// Report 报告事件
// 线程安全：可从任何 goroutine 调用
// 使用 select 防止阻塞，如果 channel 满了会丢弃事件并记录警告
func (c *ConnectionContext) Report(rpt Reportable) {
	c.cancelMu.Lock()
	if c.cancelled {
		c.cancelMu.Unlock()
		return
	}
	c.cancelMu.Unlock()

	select {
	case c.reportChan <- rpt:
		c.logger.Debug("Event reported",
			slog.String("type", rpt.ReportType()))
	default:
		c.logger.Warn("Report channel full, dropping event",
			slog.String("type", rpt.ReportType()))
	}
}

// ReportChan 获取报告 channel
func (c *ConnectionContext) ReportChan() <-chan Reportable {
	return c.reportChan
}

// WaitGroupAdd 添加 goroutine 计数
// 参考 backend-ng/internal/realtime/common/context.go:158
func (c *ConnectionContext) WaitGroupAdd() {
	c.wg.Add(1)
}

// WaitGroupDone 标记 goroutine 完成
// 参考 backend-ng/internal/realtime/common/context.go:162
func (c *ConnectionContext) WaitGroupDone() {
	c.wg.Done()
}
