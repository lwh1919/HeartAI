package processor

import (
	"context"
	"log/slog"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/infra/conversation"
	"demo/internal/interface/websocket/realtime/common"

	"github.com/google/uuid"
)

// ========================================
// Request 层 - 客户端事件处理
// 参考 backend-ng/internal/realtime/servers/pipeline/request.go
// ========================================

// onClientSessionStart 处理会话开始
// 调用应用层创建对话会话
func (p *PipelineMessageProcessor) onClientSessionStart(ctx *common.ConnectionContext, data *demov1.ClientSessionStartData) error {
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

	// 1. 调用应用层创建对话会话
	clientTimezone := "UTC" // TODO: 从客户端获取
	dialogue, err := p.conversationUsecase.StartDialogue(
		ctx.Context(),
		userID,
		charUUID,
		clientTimezone,
	)
	if err != nil {
		return p.sendError(ctx, reqID, "dialogue_start_error", err.Error())
	}

	// 保存 dialogue 聚合根
	p.dialogue = dialogue

	// 2. 直接提取配置（协议层访问领域层，数据转换，合理）
	aiConfigParams := conversation.AIConfigParams{
		EarConfig:   dialogue.Character().AIConfig().Ear,
		BrainConfig: dialogue.Character().AIConfig().Brain,
		VoiceConfig: dialogue.Character().AIConfig().Voice,
		EyeConfig:   dialogue.Character().AIConfig().Eye,
	}

	// 3. 直接创建 SessionContext（所有者职责）
	sessionCtx, err := conversation.NewSessionContext(
		ctx.Context(),
		aiConfigParams,
		p.aiFactory,
		p.logger,
	)
	if err != nil {
		return p.sendError(ctx, reqID, "session_context_error", err.Error())
	}

	// 4. Processor 持有 SessionContext（所有者）
	p.sessionCtx = sessionCtx

	p.logger.InfoContext(ctx.Context(), "SessionContext created and owned by Processor",
		slog.String("dialogue_id", dialogue.ID().String()))

	// 5. 调用领域方法开始会话
	if err := p.dialogue.StartSession(); err != nil {
		return p.sendError(ctx, reqID, "session_start_error", err.Error())
	}

	p.logger.InfoContext(ctx.Context(), "Dialogue started",
		slog.String("dialogue_id", dialogue.ID().String()))

	// 发送就绪消息
	if err := p.sendResponseStart(ctx, reqID); err != nil {
		return err
	}

	// 生成并发送打招呼消息（如果需要）
	return p.sendGreeting(ctx, reqID)
}

// sendGreeting 生成并发送打招呼消息
// TODO: 简化实现，目前暂时直接发送 RESPONSE_END
func (p *PipelineMessageProcessor) sendGreeting(ctx *common.ConnectionContext, reqID string) error {
	// 暂时跳过打招呼，直接发送 RESPONSE_END
	// TODO: 如果需要实现打招呼功能，可以通过 TurnUsecase 处理
	p.logger.DebugContext(ctx.Context(), "Skipping greeting for now")
	return p.sendResponseEnd(ctx, reqID)
}

// onClientSessionEnd 处理会话结束
// 调用应用层结束对话
func (p *PipelineMessageProcessor) onClientSessionEnd(ctx *common.ConnectionContext, data *demov1.ClientSessionEndData) error {
	reqID := data.GetReqId()

	p.logger.InfoContext(ctx.Context(), "Client session ended",
		slog.String("req_id", reqID))

	// 结束对话并整合记忆
	// 使用 sync.Once 确保只执行一次（防止连接关闭时重复调用）
	p.memoryConsolidateOnce.Do(func() {
		if p.dialogue != nil {
			// 使用独立的 context（带超时保护）
			if err := p.conversationUsecase.EndDialogue(context.Background(), p.dialogue); err != nil {
				p.logger.ErrorContext(ctx.Context(), "Failed to end dialogue",
					slog.String("error", err.Error()))
			}
		}
	})

	return nil
}

// onClientSpeechStart 处理开始说话（打断机制）
// 保存 image_url 到领域对象，打断当前 Turn
func (p *PipelineMessageProcessor) onClientSpeechStart(ctx *common.ConnectionContext, data *demov1.ClientSpeechStartData) error {
	reqID := data.GetReqId()
	imageURL := data.GetImageUrl()

	p.logger.InfoContext(ctx.Context(), "Client speech started",
		slog.String("req_id", reqID),
		slog.String("image_url", imageURL))

	// 防御性检查：确保 dialogue 已创建
	if p.dialogue == nil {
		return p.sendError(ctx, reqID, "session_not_ready", "Dialogue not started. Please send SESSION_START first.")
	}

	// 保存 image_url 到领域对象
	p.dialogue.SetLastImageURL(imageURL)

	// 打断当前 Turn（调用应用层）
	if err := p.conversationUsecase.InterruptCurrentTurn(p.dialogue); err != nil {
		// 如果没有活动的 Turn，忽略错误
		p.logger.DebugContext(ctx.Context(), "No active turn to interrupt or already ended")
	}

	return nil
}

// onClientSpeechEnd 处理结束说话（触发 Turn 处理）
// 调用应用层处理用户输入
func (p *PipelineMessageProcessor) onClientSpeechEnd(ctx *common.ConnectionContext, data *demov1.ClientSpeechEndData) error {
	reqID := data.GetReqId()
	audioURL := data.GetAudioUrl()

	// 验证音频 URL
	if audioURL == "" {
		return p.sendError(ctx, reqID, "invalid_audio", "音频 URL 不能为空")
	}

	// 防御性检查：确保 dialogue 已创建
	if p.dialogue == nil {
		return p.sendError(ctx, reqID, "session_not_ready", "Dialogue not started. Please send SESSION_START first.")
	}

	if p.sessionCtx == nil {
		return p.sendError(ctx, reqID, "no_session_context", "Session context not initialized")
	}

	// 从领域对象获取状态
	imageURL := p.dialogue.GetLastImageURL()

	// 设置当前 reqID 到领域对象
	p.dialogue.SetCurrentReqID(reqID)

	p.logger.InfoContext(ctx.Context(), "Client speech ended",
		slog.String("req_id", reqID),
		slog.String("audio_url", audioURL),
		slog.String("image_url", imageURL))

	// 发送响应开始消息
	if err := p.sendResponseStart(ctx, reqID); err != nil {
		p.logger.ErrorContext(ctx.Context(), "Failed to send response start", slog.String("error", err.Error()))
	}

	// 调用应用层处理用户输入，传递 SessionContext
	responseChan, err := p.conversationUsecase.ProcessUserInput(
		ctx.Context(),
		p.dialogue,
		p.sessionCtx,
		audioURL,
		imageURL,
	)
	if err != nil {
		return p.sendError(ctx, reqID, "turn_processing_error", err.Error())
	}

	// 启动响应转发协程（协议层 goroutine，加入 ConnectionContext 的 WaitGroup）
	ctx.WaitGroupAdd()
	go func() {
		defer ctx.WaitGroupDone()
		p.forwardTurnResponsesToWebSocket(ctx, reqID, responseChan)
	}()

	p.logger.InfoContext(ctx.Context(), "Turn processing started")
	return nil
}

// onClientTextInput 处理文本输入
// TODO: 使用 TurnUsecase 实现文本输入处理
func (p *PipelineMessageProcessor) onClientTextInput(ctx *common.ConnectionContext, data *demov1.ClientTextInputData) error {
	reqID := data.GetReqId()
	p.logger.WarnContext(ctx.Context(), "Text input not implemented yet",
		slog.String("req_id", reqID))
	return p.sendError(ctx, reqID, "not_implemented", "Text input feature not implemented yet")
}

// forwardTurnResponsesToWebSocket 转发 Turn 响应到 WebSocket
// 职责：协议转换（TurnResponse → Protobuf）
func (p *PipelineMessageProcessor) forwardTurnResponsesToWebSocket(
	ctx *common.ConnectionContext,
	reqID string,
	responseChan <-chan conversation.TurnResponse,
) {
	for resp := range responseChan {
		// 协议转换：TurnResponse → Protobuf Message
		switch resp.ResponseType {
		case conversation.ResponseTypeASRResult:
			// 发送 ASR 识别结果
			if err := p.sendASRResult(ctx, resp.ReqID, resp.Text); err != nil {
				p.logger.ErrorContext(ctx.Context(), "Failed to send ASR result",
					slog.String("error", err.Error()))
			}

		case conversation.ResponseTypeText:
			// 发送文本响应
			if err := p.sendText(ctx, resp.ReqID, resp.Text, false); err != nil {
				p.logger.ErrorContext(ctx.Context(), "Failed to send text",
					slog.String("error", err.Error()))
			}

		case conversation.ResponseTypeAudio:
			// 发送音频响应
			if err := p.sendAudio(ctx, resp.ReqID, resp.Audio, resp.IsLast); err != nil {
				p.logger.ErrorContext(ctx.Context(), "Failed to send audio",
					slog.String("error", err.Error()))
			}

			// 如果是最后一个音频片段，发送 RESPONSE_END
			if resp.IsLast {
				if err := p.sendResponseEnd(ctx, resp.ReqID); err != nil {
					p.logger.ErrorContext(ctx.Context(), "Failed to send response end",
						slog.String("error", err.Error()))
				}
			}
		}

		// 错误处理
		if resp.Error != nil {
			p.sendError(ctx, resp.ReqID, "processing_error", resp.Error.Error())
		}
	}
}
