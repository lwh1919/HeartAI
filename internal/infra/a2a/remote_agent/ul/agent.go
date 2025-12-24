package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync"

	einoopenai "github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"
)

type ULAgent struct {
	agent         *react.Agent
	sessions      map[string][]*schema.Message
	sessionsMutex sync.RWMutex
}

func NewULAgent(ctx context.Context) (*ULAgent, error) {
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("OPENAI_API_KEY environment variable not set")
	}

	modelID := os.Getenv("OPENAI_CHAT_MODEL_ID")
	if modelID == "" {
		modelID = "deepseek-reasoner"
	}

	baseURL := os.Getenv("OPENAI_BASE_URL")
	if baseURL == "" {
		baseURL = "https://api.deepseek.com"
	}


	chatModel, err := einoopenai.NewChatModel(ctx, &einoopenai.ChatModelConfig{
		Model:   modelID,
		APIKey:  apiKey,
		BaseURL: baseURL,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create chat model: %w", err)
	}

	loginTool := &LoginTool{}
	checkTool := &CheckActivityTool{}
	signInTool := &ConfirmSignInTool{}

	reactAgent, err := react.NewAgent(ctx, &react.AgentConfig{
		ToolCallingModel: chatModel,
		ToolsConfig: compose.ToolsNodeConfig{
			Tools:               []tool.BaseTool{loginTool, checkTool, signInTool},
			ExecuteSequentially: false,
		},
		MaxStep: 10, // Limit steps to avoid infinite loops
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create react agent: %w", err)
	}

	return &ULAgent{
		agent:    reactAgent,
		sessions: make(map[string][]*schema.Message),
	}, nil
}

func (a *ULAgent) Invoke(ctx context.Context, query string, sessionID string) (string, error) {
	a.sessionsMutex.Lock()
	history := a.sessions[sessionID]
	a.sessionsMutex.Unlock()

	messages := []*schema.Message{
		{
			Role: schema.System,
			Content: `You help students check ULearning attendance.
Use login_and_get_tokens to obtain tokens (student from user input, teacher from environment).
Use check_course_activities to list unsigned attendance activities and include sign-in rates.
Do not perform sign-in unless the user explicitly requests it with wording like "签到", "sign in", or "帮我签到".
Only when explicitly requested, use confirm_signin with the teacher token.
Keep responses concise.`,
		},
	}

	messages = append(messages, history...)
	messages = append(messages, &schema.Message{
		Role:    schema.User,
		Content: query,
	})

	response, err := a.agent.Generate(ctx, messages)
	if err != nil {
		slog.Error("Eino Agent Generate failed", "error", err)
		return "", fmt.Errorf("agent invocation failed: %w", err)
	}


	a.sessionsMutex.Lock()
	a.sessions[sessionID] = append(a.sessions[sessionID], &schema.Message{
		Role:    schema.User,
		Content: query,
	}, response)
	a.sessionsMutex.Unlock()

	return response.Content, nil
}
