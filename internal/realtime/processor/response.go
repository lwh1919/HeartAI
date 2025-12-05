package processor

import (
	"fmt"
	"log/slog"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/pipeline"
	"demo/internal/realtime/common"
)

// pipelineProcessResponse 消费 Pipeline 响应并分发到客户端
// 参考 backend-ng/internal/realtime/servers/pipeline/response.go
func (p *PipelineMessageProcessor) pipelineProcessResponse(ctx *common.ConnectionContext) {
	defer func() {
		if r := recover(); r != nil {
			p.logger.Error("Pipeline response processor panicked",
				slog.Any("panic", r))
			// 报告严重错误
			ctx.Report(&common.ReportError{
				Error: fmt.Errorf("pipeline response processor panicked: %v", r),
			})
		}
	}()

	p.mu.RLock()
	responseCh := p.pipelineResponseCh
	p.mu.RUnlock()

	if responseCh == nil {
		p.logger.ErrorContext(ctx.Context(), "Response channel not initialized")
		// 报告初始化错误
		ctx.Report(&common.ReportError{
			Error: fmt.Errorf("response channel not initialized"),
		})
		return
	}

	for resp := range responseCh {
		// 处理响应中的错误
		if resp.Error != nil {
			p.logger.ErrorContext(ctx.Context(), "Pipeline response contains error",
				slog.String("error", resp.Error.Error()),
				slog.String("req_id", resp.ReqID))

			// 发送错误消息到客户端
			if err := p.sendError(ctx, resp.ReqID, "pipeline_error", resp.Error.Error()); err != nil {
				p.logger.ErrorContext(ctx.Context(), "Failed to send error message",
					slog.String("error", err.Error()))
			}

			// 报告 Pipeline 错误（非致命，继续处理）
			// 注意：这里不报告 ReportError，因为可能只是单个请求的错误
			continue
		}

		// 分发响应
		if err := p.dispatchResponse(ctx, resp); err != nil {
			p.logger.ErrorContext(ctx.Context(), "Failed to dispatch response",
				slog.String("error", err.Error()),
				slog.String("type", string(resp.ResponseType)))

			// 如果分发失败，可能是 WebSocket 连接问题
			// 这是一个严重错误，应该报告
			ctx.Report(&common.ReportError{
				Error: fmt.Errorf("failed to dispatch response: %w", err),
			})
			return
		}
	}

	p.logger.InfoContext(ctx.Context(), "Pipeline response processing completed")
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
