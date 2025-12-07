package processor

import (
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	demov1 "demo/api/generated/demo/v1"
	"demo/internal/pipeline/interfaces"
	"demo/internal/realtime/common"
	"demo/internal/services/memory"

	"github.com/google/uuid"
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
	if err := p.sendResponseStart(ctx, reqID); err != nil {
		return err
	}

	// 生成并发送打招呼消息（如果有 Memory Service 和 user ID）
	return p.sendGreeting(ctx, reqID)
}

// sendGreeting 生成并发送打招呼消息
func (p *PipelineMessageProcessor) sendGreeting(ctx *common.ConnectionContext, reqID string) error {
	memoryService := p.handler.GetMemoryService()
	character := p.handler.GetCharacter()
	userID := p.handler.GetUserID()

	// 如果缺少必要条件，跳过打招呼但仍发送 RESPONSE_END
	if memoryService == nil || character == nil || userID == uuid.Nil {
		p.logger.DebugContext(ctx.Context(), "Skipping greeting: missing prerequisites",
			slog.Bool("has_memory_service", memoryService != nil),
			slog.Bool("has_character", character != nil),
			slog.Bool("has_user_id", userID != uuid.Nil))
		// 即使跳过打招呼，也要发送 RESPONSE_END，让客户端知道 SESSION_START 流程结束
		return p.sendResponseEnd(ctx, reqID)
	}

	p.logger.InfoContext(ctx.Context(), "Generating greeting message",
		slog.String("character_id", character.ID.String()),
		slog.String("user_id", userID.String()))

	// 1. 生成打招呼提示词
	clientTimezone := memory.GetCurrentTimezone()
	greetingPrompt, err := memoryService.GenerateGreetingPrompt(
		ctx.Context(),
		character.ID,
		userID,
		clientTimezone,
	)
	if err != nil {
		p.logger.ErrorContext(ctx.Context(), "Failed to generate greeting prompt",
			slog.String("error", err.Error()))
		// 生成提示词失败，仍需发送 RESPONSE_END
		return p.sendResponseEnd(ctx, reqID)
	}

	// 2. 使用 LLM 生成打招呼消息
	llmClient := p.handler.GetLLMClient()
	responseChan := make(chan interfaces.LLMResponse, 10)
	responseEndOnce := &sync.Once{}
	sendResponseEnd := func() {
		responseEndOnce.Do(func() {
			if err := p.sendResponseEnd(ctx, reqID); err != nil {
				p.logger.ErrorContext(ctx.Context(), "Failed to send greeting response end",
					slog.String("req_id", reqID),
					slog.String("error", err.Error()))
			} else {
				p.logger.DebugContext(ctx.Context(), "Greeting response end sent",
					slog.String("req_id", reqID))
			}
		})
	}

	// 启动 LLM 调用
	ctx.WaitGroupAdd()
	go func() {
		defer ctx.WaitGroupDone()
		llmClient.SendMessage(openai.UserMessage(greetingPrompt), responseChan)
	}()

	// 3. 将 LLM 响应转发给客户端（作为 TEXT）
	ctx.WaitGroupAdd()
	go func() {
		defer ctx.WaitGroupDone()
		// 保证打招呼流程有明确的结束信号，便于客户端等待 RESPONSE_END
		defer sendResponseEnd()

		for {
			select {
			case <-ctx.Context().Done():
				// 链路取消，仍然尝试发送结束信号
				sendResponseEnd()
				return
			case resp, ok := <-responseChan:
				if !ok {
					// channel 关闭，发送结束信号
					sendResponseEnd()
					return
				}

				if resp.Error != nil {
					p.logger.ErrorContext(ctx.Context(), "Greeting LLM error",
						slog.String("error", resp.Error.Error()))
					sendResponseEnd()
					return
				}

				// 发送文本响应给客户端
				if resp.Message != "" {
					// 当响应类型为 complete 时，标记 isLast=true，方便客户端等待结束
					isLast := resp.Type == interfaces.LLMResponseTypeComplete
					p.sendText2Client(ctx, reqID, resp.Message, isLast)

					// 如果已经是最后一条，直接结束循环，随后 defer 会发送 RESPONSE_END
					if isLast {
						sendResponseEnd()
						return
					}
				}
			}
		}
	}()

	// 4. 超时保护：防止上游一直不关闭 channel，确保一定发送 RESPONSE_END
	ctx.WaitGroupAdd()
	go func() {
		defer ctx.WaitGroupDone()
		select {
		case <-ctx.Context().Done():
			sendResponseEnd()
		case <-time.After(6 * time.Second):
			sendResponseEnd()
		}
	}()

	return nil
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

	// 整合记忆（在会话结束时）
	p.consolidateMemory(ctx)

	return nil
}

// consolidateMemory 整合会话记忆
func (p *PipelineMessageProcessor) consolidateMemory(ctx *common.ConnectionContext) {
	memoryService := p.handler.GetMemoryService()
	character := p.handler.GetCharacter()
	userID := p.handler.GetUserID()
	llmClient := p.handler.GetLLMClient()

	// 检查前置条件
	if memoryService == nil || character == nil || userID == uuid.Nil || llmClient == nil {
		p.logger.DebugContext(ctx.Context(), "Skipping memory consolidation: missing prerequisites",
			slog.Bool("has_memory_service", memoryService != nil),
			slog.Bool("has_character", character != nil),
			slog.Bool("has_user_id", userID != uuid.Nil),
			slog.Bool("has_llm_client", llmClient != nil))
		return
	}

	p.logger.InfoContext(ctx.Context(), "Starting memory consolidation",
		slog.String("character_id", character.ID.String()),
		slog.String("user_id", userID.String()))

	// 调用 Memory Service 进行整合
	err := memoryService.OnPipelineStop(
		ctx.Context(),
		character.ID,
		userID,
		llmClient,
	)
	if err != nil {
		// 外键约束错误通常是 Character 或 User 已被删除（测试清理）
		if strings.Contains(err.Error(), "foreign key constraint") {
			p.logger.DebugContext(ctx.Context(), "Character or User deleted, skipping memory save")
		} else {
			p.logger.ErrorContext(ctx.Context(), "Failed to consolidate memory",
				slog.String("error", err.Error()))
		}
		// 不阻止会话结束
	} else {
		p.logger.InfoContext(ctx.Context(), "Memory consolidation completed")
	}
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
