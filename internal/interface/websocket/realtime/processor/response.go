package processor

import (
	"log/slog"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/interface/protocol"
	"demo/internal/interface/websocket/realtime/common"
)

// ========================================
// Response 层 - WebSocket 消息发送
// 职责：协议转换（Protobuf 消息构造和发送）
// ========================================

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

	return protocol.SendProtoMessage(ctx.WsConn, msg)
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

	return protocol.SendProtoMessage(ctx.WsConn, msg)
}

// sendASRResult 发送 ASR 识别结果
func (p *PipelineMessageProcessor) sendASRResult(ctx *common.ConnectionContext, reqID string, asrText string) error {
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

	return protocol.SendProtoMessage(ctx.WsConn, msg)
}

// sendText 发送 LLM 文本流
func (p *PipelineMessageProcessor) sendText(ctx *common.ConnectionContext, reqID string, text string, isLast bool) error {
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

	return protocol.SendProtoMessage(ctx.WsConn, msg)
}

// sendAudio 发送 TTS 音频流
func (p *PipelineMessageProcessor) sendAudio(ctx *common.ConnectionContext, reqID string, audio []byte, isLast bool) error {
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

	return protocol.SendProtoMessage(ctx.WsConn, msg)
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

	return protocol.SendProtoMessage(ctx.WsConn, msg)
}
