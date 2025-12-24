// Package main 提供 Host Agent 核心逻辑
package multiagent

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/sashabaranov/go-openai"
)

// HostAgent Host Agent 主类
// 使用 OpenAI + Function Calling 实现智能路由
// 对应 Python HostAgent
type HostAgent struct {
	openaiClient   *openai.Client
	modelID        string
	remoteManager  *RemoteAgentManager
	sessionManager *SessionManager
}

// NewHostAgent 创建新的 Host Agent
func NewHostAgent(apiKey, baseURL, modelID string) (*HostAgent, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("OPENAI_API_KEY is required")
	}

	// 创建 OpenAI 客户端配置
	config := openai.DefaultConfig(apiKey)
	if baseURL != "" {
		config.BaseURL = baseURL
	}

	client := openai.NewClientWithConfig(config)

	if modelID == "" {
		modelID = "gpt-4o"
	}

	return &HostAgent{
		openaiClient:   client,
		modelID:        modelID,
		remoteManager:  NewRemoteAgentManager(),
		sessionManager: NewSessionManager(),
	}, nil
}

// RegisterAgent 动态注册 Remote Agent
// 对应 Python HostAgent.register_agent_card
func (h *HostAgent) RegisterAgent(agentURL string) error {
	if err := h.remoteManager.RegisterAgentByURL(agentURL); err != nil {
		return err
	}

	log.Printf("✅ Successfully registered agent from %s", agentURL)
	return nil
}

// ProcessMessage 处理用户消息
// 核心 ReAct 循环实现
// 对应 Python ADK Agent 的自动循环机制
func (h *HostAgent) ProcessMessage(ctx context.Context, userInput, sessionID string) (string, error) {
	// 1. 获取或创建会话
	session := h.sessionManager.GetOrCreate(sessionID)

	// 2. 构造系统提示词
	systemPrompt := h.buildSystemPrompt(session)

	// 3. 构造消息列表
	messages := []openai.ChatCompletionMessage{
		{
			Role:    openai.ChatMessageRoleSystem,
			Content: systemPrompt,
		},
	}

	// 添加历史对话
	messages = append(messages, session.ConversationHistory...)

	// 添加当前用户输入
	userMessage := openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleUser,
		Content: userInput,
	}
	messages = append(messages, userMessage)

	// 4. ReAct 循环 (最多 10 次迭代)
	maxIterations := 10
	var finalResponse string

	for iteration := 0; iteration < maxIterations; iteration++ {
		// 调用 OpenAI
		resp, err := h.openaiClient.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
			Model:    h.modelID,
			Messages: messages,
			Tools:    GetToolDefinitions(),
		})
		if err != nil {
			return "", fmt.Errorf("openai request failed: %w", err)
		}

		if len(resp.Choices) == 0 {
			return "", fmt.Errorf("no response from openai")
		}

		choice := resp.Choices[0]
		assistantMessage := choice.Message

		// 添加 Assistant 消息到历史
		messages = append(messages, assistantMessage)

		// 如果没有工具调用，说明 LLM 给出了最终回复
		if len(assistantMessage.ToolCalls) == 0 {
			finalResponse = assistantMessage.Content
			break
		}

		// 执行所有工具调用
		for _, toolCall := range assistantMessage.ToolCalls {
			log.Printf("🔧 Executing tool: %s", toolCall.Function.Name)

			result, err := ExecuteTool(ctx, toolCall, h.remoteManager, h.sessionManager, sessionID)
			if err != nil {
				log.Printf("⚠️  Tool execution error: %v", err)
				result = fmt.Sprintf("Error: %v", err)
			}

			// 添加工具结果到消息列表
			toolMessage := openai.ChatCompletionMessage{
				Role:       openai.ChatMessageRoleTool,
				Content:    result,
				ToolCallID: toolCall.ID,
			}
			messages = append(messages, toolMessage)
		}
	}

	// 5. 保存对话历史
	h.sessionManager.AddMessage(sessionID, userMessage)
	if finalResponse != "" {
		h.sessionManager.AddMessage(sessionID, openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleAssistant,
			Content: finalResponse,
		})
	}

	if finalResponse == "" {
		finalResponse = "I've processed your request, but couldn't generate a final response."
	}

	return finalResponse, nil
}

// buildSystemPrompt 构造系统提示词
// 对应 Python HostAgent.root_instruction
func (h *HostAgent) buildSystemPrompt(session *SessionState) string {
	agentsList := h.remoteManager.ListAgentsFormatted()
	activeAgent := "None"
	if session.SessionActive && session.ActiveAgent != "" {
		activeAgent = session.ActiveAgent
	}

	return fmt.Sprintf(`You are an expert delegator that can delegate the user request to the appropriate remote agents.

Discovery:
- You can use 'list_remote_agents' to list the available remote agents you can use to delegate the task.

Execution:
- For actionable tasks, you can use 'send_task' to assign tasks to remote agents to perform.
- Be sure to include the remote agent name when you respond to the user.

Please rely on tools to address the request, and don't make up the response. If you are not sure, please ask the user for more details.
Focus on the most recent parts of the conversation primarily.

If there is an active agent, send the request to that agent.

Available Agents:
%s

Current Active Agent: %s
Session ID: %s`, agentsList, activeAgent, session.SessionID)
}

// GetRemoteManager 获取 Remote Agent 管理器 (用于 CLI)
func (h *HostAgent) GetRemoteManager() *RemoteAgentManager {
	return h.remoteManager
}

// GetSessionManager 获取会话管理器 (用于 CLI)
func (h *HostAgent) GetSessionManager() *SessionManager {
	return h.sessionManager
}

// GetModelID 获取当前使用的 Model ID
func (h *HostAgent) GetModelID() string {
	return h.modelID
}

// LoadInitialAgents 从环境变量或命令行参数加载初始 Agents
func (h *HostAgent) LoadInitialAgents(agentURLs []string) error {
	for _, url := range agentURLs {
		if err := h.RegisterAgent(url); err != nil {
			log.Printf("⚠️  Failed to register agent %s: %v", url, err)
			continue
		}
	}

	count := h.remoteManager.Count()
	if count == 0 {
		log.Println("⚠️  No agents registered. Use /add <agent_url> to add agents.")
	} else {
		log.Printf("📋 Loaded %d remote agent(s)", count)
	}

	return nil
}

// NewHostAgentFromEnv 从环境变量创建 Host Agent
func NewHostAgentFromEnv() (*HostAgent, error) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("OPENAI_API_KEY environment variable not set")
	}

	baseURL := os.Getenv("OPENAI_BASE_URL")
	modelID := os.Getenv("OPENAI_MODEL")
	if modelID == "" {
		modelID = "gpt-4o"
	}

	return NewHostAgent(apiKey, baseURL, modelID)
}
