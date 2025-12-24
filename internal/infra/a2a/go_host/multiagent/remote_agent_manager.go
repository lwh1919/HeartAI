// Package main 提供 Remote Agent 管理功能
package multiagent

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/google/uuid"
	common "demo/internal/infra/a2a/go_common"
)

// RemoteAgentManager Remote Agent 管理器
// 对应 Python 的 RemoteAgentConnections 集合
type RemoteAgentManager struct {
	agents map[string]*RegisteredAgent
	mu     sync.RWMutex
}

// NewRemoteAgentManager 创建新的 Agent 管理器
func NewRemoteAgentManager() *RemoteAgentManager {
	return &RemoteAgentManager{
		agents: make(map[string]*RegisteredAgent),
	}
}

// RegisterAgent 注册 Agent (通过 AgentCard)
// 对应 Python HostAgent.__init__ 和 register_agent_card
func (m *RemoteAgentManager) RegisterAgent(card *common.AgentCard) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if card == nil {
		return fmt.Errorf("agent card is nil")
	}

	if card.Name == "" {
		return fmt.Errorf("agent name is empty")
	}

	// 创建 A2A 客户端（使用构造函数以正确初始化 HTTP 客户端）
	client := common.NewA2AClient(card)

	m.agents[card.Name] = &RegisteredAgent{
		Card:   card,
		Client: client,
	}

	return nil
}

// RegisterAgentByURL 通过 URL 注册 Agent
// 自动获取 AgentCard
func (m *RemoteAgentManager) RegisterAgentByURL(agentURL string) error {
	// 获取 AgentCard
	resolver := common.NewCardResolver(agentURL)
	card, err := resolver.GetAgentCard()
	if err != nil {
		return fmt.Errorf("failed to fetch agent card from %s: %w", agentURL, err)
	}

	return m.RegisterAgent(card)
}

// GetAgent 获取指定名称的 Agent
func (m *RemoteAgentManager) GetAgent(name string) (*RegisteredAgent, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	agent, exists := m.agents[name]
	if !exists {
		return nil, fmt.Errorf("agent %s not found", name)
	}

	return agent, nil
}

// RemoveAgent 移除指定 Agent
func (m *RemoteAgentManager) RemoveAgent(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.agents[name]; !exists {
		return fmt.Errorf("agent %s not found", name)
	}

	delete(m.agents, name)
	return nil
}

// ListAgents 列出所有 Agent 信息
// 对应 Python list_remote_agents 工具
func (m *RemoteAgentManager) ListAgents() []AgentInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	agents := make([]AgentInfo, 0, len(m.agents))
	for _, agent := range m.agents {
		agents = append(agents, AgentInfo{
			Name:        agent.Card.Name,
			Description: agent.Card.Description,
			URL:         agent.Card.URL,
			Streaming:   agent.Card.Capabilities.Streaming,
		})
	}

	return agents
}

// ListAgentsFormatted 返回格式化的 Agent 列表字符串
// 用于构造系统提示词
func (m *RemoteAgentManager) ListAgentsFormatted() string {
	agents := m.ListAgents()
	if len(agents) == 0 {
		return "No agents registered."
	}

	result := ""
	for i, agent := range agents {
		agentJSON, _ := json.MarshalIndent(agent, "", "  ")
		result += string(agentJSON)
		if i < len(agents)-1 {
			result += "\n"
		}
	}
	return result
}

// SendTask 发送任务给指定 Agent
// 对应 Python RemoteAgentConnections.send_task
func (m *RemoteAgentManager) SendTask(ctx context.Context, agentName, message, sessionID, taskID string, outputModes []string) (*common.Task, error) {
	agent, err := m.GetAgent(agentName)
	if err != nil {
		return nil, err
	}

	// 生成 message_id
	messageID := uuid.New().String()

	// 使用默认输出模式或用户指定的输出模式
	acceptedOutputModes := []string{"text", "text/plain", "image/png"}
	if len(outputModes) > 0 {
		acceptedOutputModes = outputModes
	}

	// 构造任务参数
	params := common.TaskSendParams{
		ID:        taskID,
		SessionID: sessionID,
		Message: common.Message{
			Role: "user",
			Parts: []interface{}{
				common.TextPart{Type: "text", Text: message},
			},
			Metadata: map[string]interface{}{
				"conversation_id": sessionID,
				"message_id":      messageID,
			},
		},
		AcceptedOutputModes: acceptedOutputModes,
		Metadata: map[string]interface{}{
			"conversation_id": sessionID,
		},
	}

	// 优先使用流式模式 (对应 Python 逻辑)
	if agent.Card.Capabilities.Streaming {
		task, err := agent.Client.SendTaskStreaming(params, nil)
		if err != nil {
			return nil, fmt.Errorf("streaming task failed: %w", err)
		}
		return task, nil
	}

	// 非流式模式
	task, err := agent.Client.SendTask(params)
	if err != nil {
		return nil, fmt.Errorf("sync task failed: %w", err)
	}

	return task, nil
}

// Count 返回已注册的 Agent 数量
func (m *RemoteAgentManager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.agents)
}

