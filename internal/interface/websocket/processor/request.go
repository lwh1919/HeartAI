package processor

import (
	"log/slog"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/biz/ports"
	wscontext "demo/internal/interface/websocket/context"

	"github.com/google/uuid"
)

// ========================================
// Request 层 - 客户端事件处理
// 参考 backend-ng/internal/realtime/servers/pipeline/request.go
// ========================================

// onClientSessionStart 处理会话开始 ⭐ 大幅简化
func (p *MessageProcessor) onClientSessionStart(ctx *wscontext.ConnectionContext, data *demov1.ClientSessionStartData) error {
	reqID := data.GetReqId()
	characterID := data.GetCharacterId()

	// 解析 characterID
	charUUID, err := uuid.Parse(characterID)
	if err != nil {
		return p.sendError(ctx, reqID, "invalid_character_id", "Invalid character ID format")
	}

	// TODO: 从 JWT token 或 query 参数中获取 userID
	// 目前使用固定的 userID 用于测试
	userID, _ := uuid.Parse("550e8400-e29b-41d4-a716-446655440000")

	p.logger.InfoContext(ctx.Context(), "Client session started",
		slog.String("req_id", reqID),
		slog.String("character_id", characterID),
		slog.String("user_id", userID.String()))

	// 1. 调用应用层创建Session（包含Runtime创建）⭐
	clientTimezone := data.GetClientTimezone()
	if clientTimezone == "" {
		clientTimezone = "UTC"
	}

	session, err := p.conversationUsecase.CreateSession(
		ctx.Context(),
		userID,
		charUUID,
		clientTimezone,
	)
	if err != nil {
		return p.sendError(ctx, reqID, "session_create_error", err.Error())
	}

	// 2. 接口层持有Session（连接期间）⭐
	p.session = session

	p.logger.InfoContext(ctx.Context(), "Session created",
		slog.String("session_id", session.ID().String()))

	// 3. 发送就绪消息
	if err := p.sendResponseStart(ctx, reqID); err != nil {
		return err
	}

	// 4. 生成并发送打招呼消息（如果需要）
	return p.sendGreeting(ctx, data)
}

// sendGreeting 生成并发送打招呼消息
func (p *MessageProcessor) sendGreeting(ctx *wscontext.ConnectionContext, data *demov1.ClientSessionStartData) error {
	reqID := data.GetReqId()
	clientLanguage := data.GetClientLanguage()
	clientTimezone := data.GetClientTimezone()

	if clientTimezone == "" {
		clientTimezone = "UTC"
	}

	// 生成打招呼提示词
	greetingPrompt, err := p.conversationUsecase.GenerateGreeting(
		ctx.Context(),
		p.session, // 传递Session
		clientLanguage,
		clientTimezone,
	)
	if err != nil {
		p.logger.WarnContext(ctx.Context(), "Failed to generate greeting",
			slog.String("error", err.Error()))
		return p.sendResponseEnd(ctx, reqID)
	}

	if greetingPrompt == "" {
		p.logger.DebugContext(ctx.Context(), "No greeting needed")
		return p.sendResponseEnd(ctx, reqID)
	}

	p.logger.InfoContext(ctx.Context(), "Sending auto greeting",
		slog.String("greeting", greetingPrompt))

	// ✅ 直接返回打招呼文本（不调用AI，不记录到对话历史）⭐
	// 关键设计：打招呼是协议层行为，不影响领域层的对话历史
	// 模仿backend-ng：直接发送文本，不消耗AI调用
	p.sendText(ctx, reqID, greetingPrompt, true)

	// ❌ 不调用UpdateTurn：打招呼不应该记录到对话历史中
	// 原因：打招呼是系统行为，不是真实的用户-AI对话

	return p.sendResponseEnd(ctx, reqID)
}

// onClientSessionEnd 处理会话结束消息（可选）
// 注意：主要清理逻辑在 OnConnectionClose 中，这里只做记录
func (p *MessageProcessor) onClientSessionEnd(ctx *wscontext.ConnectionContext, data *demov1.ClientSessionEndData) error {
	reqID := data.GetReqId()

	p.logger.InfoContext(ctx.Context(), "Client session end requested",
		slog.String("req_id", reqID))

	// 主要清理逻辑在 OnConnectionClose 中统一处理
	// 这里只记录日志，让客户端主动断开连接即可
	return nil
}

// onClientSpeechStart 处理开始说话
func (p *MessageProcessor) onClientSpeechStart(ctx *wscontext.ConnectionContext, data *demov1.ClientSpeechStartData) error {
	reqID := data.GetReqId()
	imageURL := data.GetImageUrl()

	p.logger.InfoContext(ctx.Context(), "Client speech started",
		slog.String("req_id", reqID),
		slog.String("image_url", imageURL))

	if p.session == nil {
		return p.sendError(ctx, reqID, "session_not_ready", "Session not started")
	}

	// 保存 image_url（协议层状态）
	p.lastImageURL = imageURL

	// 打断逻辑：用户开始说话，立即停止 AI 的回复
	p.session.CancelCurrentProcess()

	p.logger.DebugContext(ctx.Context(), "AI response interrupted by user speech")

	return nil
}

// onClientSpeechEnd 处理结束说话
func (p *MessageProcessor) onClientSpeechEnd(ctx *wscontext.ConnectionContext, data *demov1.ClientSpeechEndData) error {
	reqID := data.GetReqId()
	audioURL := data.GetAudioUrl()

	if audioURL == "" {
		return p.sendError(ctx, reqID, "invalid_audio", "Audio URL is required")
	}

	if p.session == nil {
		return p.sendError(ctx, reqID, "session_not_ready", "Session not started")
	}

	// 发送响应开始消息
	if err := p.sendResponseStart(ctx, reqID); err != nil {
		return p.sendError(ctx, reqID, "send_error", "Failed to send response start")
	}

	// 调用应用层编排（消除接口层编排逻辑）
	eventChan, err := p.conversationUsecase.ProcessSpeechForSession(
		ctx.Context(),
		p.session,
		audioURL,
		p.lastImageURL,
	)
	if err != nil {
		return p.sendError(ctx, reqID, "process_error", err.Error())
	}

	// 启动响应转发协程
	ctx.WaitGroupAdd()
	go func() {
		defer ctx.WaitGroupDone()
		p.handleRuntimeEvents(ctx, reqID, eventChan, "")
	}()

	return nil
}

// onClientTextInput 处理文本输入
func (p *MessageProcessor) onClientTextInput(ctx *wscontext.ConnectionContext, data *demov1.ClientTextInputData) error {
	reqID := data.GetReqId()
	text := data.GetText()
	imageURL := data.GetImageUrl()

	// 验证输入
	if text == "" {
		return p.sendError(ctx, reqID, "invalid_text", "Text is required")
	}

	if p.session == nil {
		return p.sendError(ctx, reqID, "session_not_ready", "Session not started")
	}

	// 发送响应开始消息
	if err := p.sendResponseStart(ctx, reqID); err != nil {
		return p.sendError(ctx, reqID, "send_error", "Failed to send response start")
	}

	// 调用应用层编排（处理文本输入）
	eventChan, err := p.conversationUsecase.ProcessTextForSession(
		ctx.Context(),
		p.session,
		text,
		imageURL,
	)
	if err != nil {
		return p.sendError(ctx, reqID, "process_error", err.Error())
	}

	// 启动响应转发协程
	ctx.WaitGroupAdd()
	go func() {
		defer ctx.WaitGroupDone()
		p.handleRuntimeEvents(ctx, reqID, eventChan, text)
	}()

	return nil
}

// handleRuntimeEvents 处理运行时事件（协议转换）
func (p *MessageProcessor) handleRuntimeEvents(
	ctx *wscontext.ConnectionContext,
	reqID string,
	eventChan <-chan ports.RuntimeEvent,
	userInput string,
) {
	var aiResponse string

	for event := range eventChan {
		switch event.Type {
		case ports.RuntimeEventASR:
			userInput = event.ASRResult
			p.sendASRResult(ctx, reqID, userInput)

		case ports.RuntimeEventLLM:
			if event.LLMChunk != "" {
				p.sendText(ctx, reqID, event.LLMChunk, false)
			}
			if event.LLMComplete != "" {
				aiResponse = event.LLMComplete
			}

		case ports.RuntimeEventTTS:
			if len(event.TTSChunk) > 0 {
				p.sendAudio(ctx, reqID, event.TTSChunk, event.IsLast)
			}

			if event.IsLast {
				// TODO(DDD): 接口层调用业务方法违反架构分层
				// 理想情况：领域层 session.ProcessSpeech 应该包装事件流，在流结束时自动调用 UpdateTurn
				// 当前方案：接口层需要监听事件流并手动调用（技术债）
				err := p.session.UpdateTurn(userInput, aiResponse)
				if err != nil {
					p.logger.ErrorContext(ctx.Context(), "Failed to update turn",
						slog.String("error", err.Error()))
				}
				p.sendResponseEnd(ctx, reqID)
			}

		case ports.RuntimeEventVLM:
			if event.VLMResult != "" {
				p.logger.InfoContext(ctx.Context(), "VLM analysis result",
					slog.String("result", event.VLMResult))
			}
			err := p.session.UpdateTurnByVlm(event.VLMResult)
			if err != nil {
				p.logger.ErrorContext(ctx.Context(), "Failed to update turn By VLM",
					slog.String("error", err.Error()))
			}
		case ports.RuntimeEventError:
			p.sendError(ctx, reqID, "runtime_error", event.Error.Error())
		}
	}
}
