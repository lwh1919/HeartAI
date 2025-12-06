package processor

import (
	"fmt"
	"log/slog"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/realtime/common"

	"github.com/openai/openai-go"
)

// HandleMessage 路由消息到对应的处理器
// 参考 backend-ng/internal/realtime/servers/pipeline/connection.go
func (p *PipelineMessageProcessor) HandleMessage(ctx *common.ConnectionContext, msg *demov1.Message) error {
	p.logger.DebugContext(ctx.Context(), "Handling message",
		slog.String("type", msg.Type.String()),
		slog.String("req_id", msg.RequestId))

	switch msg.Type {
	case demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_START:
		return p.onClientSessionStart(ctx, msg.GetClientSessionStart())
	case demov1.MessageType_MESSAGE_TYPE_CLIENT_SESSION_END:
		return p.onClientSessionEnd(ctx, msg.GetClientSessionEnd())
	case demov1.MessageType_MESSAGE_TYPE_CLIENT_SPEECH_START:
		return p.onClientSpeechStart(ctx, msg.GetClientSpeechStart())
	case demov1.MessageType_MESSAGE_TYPE_CLIENT_SPEECH_END:
		return p.onClientSpeechEnd(ctx, msg.GetClientSpeechEnd())
	case demov1.MessageType_MESSAGE_TYPE_CLIENT_TEXT_INPUT:
		return p.onClientTextInput(ctx, msg.GetClientTextInput())
	default:
		p.logger.WarnContext(ctx.Context(), "Unknown message type",
			slog.String("type", msg.Type.String()))
		return fmt.Errorf("unknown message type: %s", msg.Type.String())
	}
}

// onClientSessionStart 处理会话开始
func (p *PipelineMessageProcessor) onClientSessionStart(ctx *common.ConnectionContext, data *demov1.ClientSessionStartData) error {
	reqID := data.GetReqId()
	characterID := data.GetCharacterId()

	p.logger.InfoContext(ctx.Context(), "Client session started",
		slog.String("req_id", reqID),
		slog.String("character_id", characterID))

	// 加载角色
	if err := p.handler.LoadCharacter(ctx.Context(), characterID); err != nil {
		return p.sendError(ctx, reqID, "character_load_error", err.Error())
	}

	// 初始化 AI Clients
	if err := p.handler.InitClients(ctx.Context(), ctx.GetConnID()); err != nil {
		return p.sendError(ctx, reqID, "client_init_error", err.Error())
	}

	// 将 Clients 设置到 ConnectionContext
	ctx.SetClients(
		p.handler.GetASRClient(),
		p.handler.GetLLMClient(),
		p.handler.GetTTSClient(),
		p.handler.GetVLMClient(),
	)

	// 发送就绪消息
	return p.sendResponseStart(ctx, reqID)
}

// onClientSessionEnd 处理会话结束
func (p *PipelineMessageProcessor) onClientSessionEnd(ctx *common.ConnectionContext, data *demov1.ClientSessionEndData) error {
	reqID := data.GetReqId()

	p.logger.InfoContext(ctx.Context(), "Client session ended",
		slog.String("req_id", reqID))

	// 清理当前 Pipeline
	if p.currentPipeline != nil {
		p.pipelineCleanup(ctx)
	}

	return nil
}

// onClientSpeechStart 处理开始说话（打断机制）
// 保存 image_url，打断当前 Pipeline
func (p *PipelineMessageProcessor) onClientSpeechStart(ctx *common.ConnectionContext, data *demov1.ClientSpeechStartData) error {
	reqID := data.GetReqId()
	imageURL := data.GetImageUrl()

	p.logger.InfoContext(ctx.Context(), "Client speech started",
		slog.String("req_id", reqID),
		slog.String("image_url", imageURL))

	// 保存 image_url
	p.mu.Lock()
	p.currentImageURL = imageURL
	p.mu.Unlock()

	// 打断当前 Pipeline
	if p.started && p.cancelPipeline != nil {
		p.logger.InfoContext(ctx.Context(), "Interrupting current pipeline")
		p.pipelineCleanup(ctx)
	}

	p.started = true

	return nil
}

// onClientSpeechEnd 处理结束说话（触发 Pipeline 处理）
// 清理旧 Pipeline、创建新 Pipeline、启动音频处理
func (p *PipelineMessageProcessor) onClientSpeechEnd(ctx *common.ConnectionContext, data *demov1.ClientSpeechEndData) error {
	reqID := data.GetReqId()
	audioURL := data.GetAudioUrl()

	// 验证音频 URL
	if audioURL == "" {
		return p.sendError(ctx, reqID, "invalid_audio", "音频 URL 不能为空")
	}

	p.mu.Lock()
	imageURL := p.currentImageURL
	p.mu.Unlock()

	p.logger.InfoContext(ctx.Context(), "Client speech ended",
		slog.String("req_id", reqID),
		slog.String("audio_url", audioURL),
		slog.String("image_url", imageURL))

	// 防御性检查：确保 AI Clients 已初始化
	if p.handler.GetTTSClient() == nil || p.handler.GetLLMClient() == nil || p.handler.GetASRClient() == nil {
		return p.sendError(ctx, reqID, "session_not_ready", "AI clients not initialized. Please send SESSION_START first.")
	}

	// 检查并清理旧 Pipeline
	p.mu.Lock()
	hasPreviousPipeline := p.currentPipeline != nil
	p.mu.Unlock()

	if hasPreviousPipeline {
		p.logger.InfoContext(ctx.Context(), "Cleaning up previous pipeline")
		p.pipelineCleanup(ctx)
	}

	// 创建新 Pipeline
	if err := p.pipelineInit(ctx, reqID); err != nil {
		return fmt.Errorf("failed to initialize pipeline: %w", err)
	}

	// 发送响应开始消息
	if err := p.sendResponseStart(ctx, reqID); err != nil {
		p.logger.ErrorContext(ctx.Context(), "Failed to send response start", slog.String("error", err.Error()))
	}

	// 启动 Pipeline 处理（使用 URL）
	// 参考 backend-ng/internal/realtime/servers/pipeline/connection.go:103
	ctx.WaitGroupAdd()
	go func() {
		defer ctx.WaitGroupDone()
		p.pipelineStartAudio(ctx, audioURL, imageURL)
	}()

	// 启动响应消费
	// 参考 backend-ng/internal/realtime/servers/pipeline/request.go:92-95
	ctx.WaitGroupAdd()
	go func() {
		defer ctx.WaitGroupDone()
		p.pipelineProcessResponse(ctx)
	}()

	p.logger.InfoContext(ctx.Context(), "Pipeline started successfully")

	return nil
}

// onClientTextInput 处理文本输入
func (p *PipelineMessageProcessor) onClientTextInput(ctx *common.ConnectionContext, data *demov1.ClientTextInputData) error {
	reqID := data.GetReqId()
	text := data.GetText()
	imageURL := data.GetImageUrl()

	// 验证文本输入
	if text == "" {
		return p.sendError(ctx, reqID, "invalid_text", "文本内容不能为空")
	}

	p.logger.InfoContext(ctx.Context(), "Client text input",
		slog.String("req_id", reqID),
		slog.String("text", text),
		slog.String("image_url", imageURL))

	// 防御性检查：确保 AI Clients 已初始化
	if p.handler.GetTTSClient() == nil || p.handler.GetLLMClient() == nil || p.handler.GetASRClient() == nil {
		return p.sendError(ctx, reqID, "session_not_ready", "AI clients not initialized. Please send SESSION_START first.")
	}

	// 检查并清理旧 Pipeline
	p.mu.Lock()
	hasPreviousPipeline := p.currentPipeline != nil
	p.mu.Unlock()

	if hasPreviousPipeline {
		p.logger.InfoContext(ctx.Context(), "Cleaning up previous pipeline before text input")
		p.pipelineCleanup(ctx)
	}

	// 创建新 Pipeline
	if err := p.pipelineInit(ctx, reqID); err != nil {
		return fmt.Errorf("failed to initialize pipeline: %w", err)
	}

	// 发送响应开始消息
	if err := p.sendResponseStart(ctx, reqID); err != nil {
		p.logger.ErrorContext(ctx.Context(), "Failed to send response start", slog.String("error", err.Error()))
	}

	// 启动 Pipeline 处理（文本输入）
	userMessage := openai.UserMessage(text)
	ctx.WaitGroupAdd()
	go func() {
		defer ctx.WaitGroupDone()
		p.pipelineStartText(ctx, userMessage, imageURL)
	}()

	// 启动响应消费
	ctx.WaitGroupAdd()
	go func() {
		defer ctx.WaitGroupDone()
		p.pipelineProcessResponse(ctx)
	}()

	p.logger.InfoContext(ctx.Context(), "Text input pipeline started successfully")

	return nil
}

// pipelineStartAudio 启动音频处理 Pipeline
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
