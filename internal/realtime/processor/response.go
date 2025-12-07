package processor

import (
	"fmt"
	"log/slog"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/pipeline"
	"demo/internal/realtime/common"
)

// pipelineProcessResponse 消费 Pipeline 响应并分发到客户端
// 参考 backend-ng/internal/realtime/servers/pipeline/request.go:441-526
//
// 重要：不在 defer 中 cleanup！cleanup 应该由以下调用：
// 1. pipelineComplete (正常结束)
// 2. onClientTextInput (打断)
// 3. onClientSessionEnd (会话结束)
// 4. StopConnection (连接关闭)
func (p *PipelineMessageProcessor) pipelineProcessResponse(ctx *common.ConnectionContext) {
	p.mu.RLock()
	responseCh := p.pipelineResponseCh
	processingCtx := p.processingCtx
	p.mu.RUnlock()

	if responseCh == nil {
		p.logger.ErrorContext(ctx.Context(), "Response channel not initialized")
		return
	}

	if processingCtx == nil {
		p.logger.WarnContext(ctx.Context(), "Processing context is nil")
		return
	}

	// 获取当前 reqID，用于在 context 取消时发送 RESPONSE_END
	p.mu.RLock()
	reqID := p.currentReqID
	p.mu.RUnlock()

	for {
		select {
		case <-ctx.Context().Done():
			p.logger.InfoContext(ctx.Context(), "Response consumer: connection context cancelled")
			return

		case <-processingCtx.Done():
			p.logger.WarnContext(ctx.Context(), "Response consumer: processing context cancelled")
			// 发送 RESPONSE_END，让客户端知道这个请求被打断了
			if reqID != "" {
				_ = p.sendResponseEnd(ctx, reqID)
			}
			return

		case resp, ok := <-responseCh:
			if !ok {
				p.logger.InfoContext(ctx.Context(), "Response channel closed")
				return
			}

			// 处理响应中的错误
			if resp.Error != nil {
				p.logger.ErrorContext(ctx.Context(), "Pipeline response error",
					slog.String("error", resp.Error.Error()),
					slog.String("req_id", resp.ReqID))

				if err := p.sendError(ctx, resp.ReqID, "pipeline_error", resp.Error.Error()); err != nil {
					p.logger.ErrorContext(ctx.Context(), "Failed to send error",
						slog.String("error", err.Error()))
				}
				continue
			}

			// 分发响应
			if err := p.dispatchResponse(ctx, resp); err != nil {
				p.logger.ErrorContext(ctx.Context(), "Failed to dispatch response",
					slog.String("error", err.Error()),
					slog.String("type", string(resp.ResponseType)))
				continue
			}

			// 关键：当 IsLast 为 true 时，发送 RESPONSE_END 并退出
			// 参考 backend-ng: response.IsLast -> pipelineComplete -> sendResponseEnd
			if resp.IsLast {
				p.pipelineComplete(ctx, resp.ReqID)
				return
			}
		}
	}
}

// pipelineComplete Pipeline 处理完成，发送 RESPONSE_END 并清理资源
// 参考 backend-ng/internal/realtime/servers/pipeline/request.go:367-393
func (p *PipelineMessageProcessor) pipelineComplete(ctx *common.ConnectionContext, reqID string) {
	p.logger.InfoContext(ctx.Context(), "Pipeline complete",
		slog.String("req_id", reqID))

	if err := p.sendResponseEnd(ctx, reqID); err != nil {
		p.logger.ErrorContext(ctx.Context(), "Failed to send response end",
			slog.String("error", err.Error()),
			slog.String("req_id", reqID))
	}

	// 清理 Pipeline 资源（参考 backend-ng）
	p.pipelineCleanup(ctx)

	p.started = false
}

// dispatchResponse 分发响应到对应的处理器
func (p *PipelineMessageProcessor) dispatchResponse(ctx *common.ConnectionContext, resp pipeline.PipelineResponse) error {
	if resp.Error != nil {
		return p.sendError(ctx, resp.ReqID, "pipeline_error", resp.Error.Error())
	}

	switch resp.ResponseType {
	case pipeline.PipelineResponseTypeASRResult:
		return p.sendASR2Client(ctx, resp.ReqID, resp.Text)
	case pipeline.PipelineResponseTypeText:
		return p.sendText2Client(ctx, resp.ReqID, resp.Text, resp.IsLast)
	case pipeline.PipelineResponseTypeAudio:
		return p.sendAudio2Client(ctx, resp.ReqID, resp.Audio, resp.IsLast)
	default:
		return fmt.Errorf("unknown response type: %s", resp.ResponseType)
	}
}

// sendResponseStart 发送响应开始消息
func (p *PipelineMessageProcessor) sendResponseStart(ctx *common.ConnectionContext, reqID string) error {
	msg := &demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_START,
		RequestId: reqID,
		Data: &demov1.Message_ServerResponseStart{
			ServerResponseStart: &demov1.ServerResponseStartData{
				ReqId:   reqID,
				Message: "Processing started",
			},
		},
	}

	return ctx.WsConn.SendProtoMessage(msg)
}

// sendResponseEnd 发送响应结束消息
func (p *PipelineMessageProcessor) sendResponseEnd(ctx *common.ConnectionContext, reqID string) error {
	msg := &demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_END,
		RequestId: reqID,
		Data: &demov1.Message_ServerResponseEnd{
			ServerResponseEnd: &demov1.ServerResponseEndData{
				ReqId:   reqID,
				Message: "Processing completed",
			},
		},
	}

	return ctx.WsConn.SendProtoMessage(msg)
}

// sendASR2Client 发送 ASR 识别结果
func (p *PipelineMessageProcessor) sendASR2Client(ctx *common.ConnectionContext, reqID string, asrText string) error {
	msg := &demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_ASR_RESULT,
		RequestId: reqID,
		Data: &demov1.Message_ServerAsrResult{
			ServerAsrResult: &demov1.ServerASRResultData{
				ReqId:   reqID,
				AsrText: asrText,
			},
		},
	}

	p.logger.DebugContext(ctx.Context(), "Sending ASR result",
		slog.String("req_id", reqID),
		slog.String("text", asrText))

	return ctx.WsConn.SendProtoMessage(msg)
}

// sendText2Client 发送 LLM 文本流
func (p *PipelineMessageProcessor) sendText2Client(ctx *common.ConnectionContext, reqID string, text string, isLast bool) error {
	msg := &demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_TEXT,
		RequestId: reqID,
		Data: &demov1.Message_ServerText{
			ServerText: &demov1.ServerTextData{
				ReqId:  reqID,
				Text:   text,
				IsLast: isLast,
			},
		},
	}

	p.logger.DebugContext(ctx.Context(), "Sending text",
		slog.String("req_id", reqID),
		slog.String("text", text),
		slog.Bool("is_last", isLast))

	return ctx.WsConn.SendProtoMessage(msg)
}

// sendAudio2Client 发送 TTS 音频流
func (p *PipelineMessageProcessor) sendAudio2Client(ctx *common.ConnectionContext, reqID string, audio []byte, isLast bool) error {
	msg := &demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_SERVER_RESPONSE_AUDIO,
		RequestId: reqID,
		Data: &demov1.Message_ServerAudio{
			ServerAudio: &demov1.ServerAudioData{
				ReqId:      reqID,
				Audio:      audio,
				IsLast:     isLast,
				SampleRate: 24000, // TTS 输出采样率
			},
		},
	}

	p.logger.DebugContext(ctx.Context(), "Sending audio",
		slog.String("req_id", reqID),
		slog.Int("size", len(audio)),
		slog.Bool("is_last", isLast))

	return ctx.WsConn.SendProtoMessage(msg)
}

// sendError 发送错误消息
func (p *PipelineMessageProcessor) sendError(ctx *common.ConnectionContext, reqID string, code string, message string) error {
	msg := &demov1.Message{
		Type:      demov1.MessageType_MESSAGE_TYPE_ERROR,
		RequestId: reqID,
		Data: &demov1.Message_ServerError{
			ServerError: &demov1.ServerErrorData{
				ReqId:   reqID,
				Code:    code,
				Message: message,
			},
		},
	}

	p.logger.ErrorContext(ctx.Context(), "Sending error",
		slog.String("req_id", reqID),
		slog.String("code", code),
		slog.String("message", message))

	return ctx.WsConn.SendProtoMessage(msg)
}
