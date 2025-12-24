// Package main 提供会话状态管理
package multiagent

import (
	"sync"

	"github.com/google/uuid"
	"github.com/sashabaranov/go-openai"
)

// SessionManager 会话管理器
// 管理多个会话的状态，线程安全
type SessionManager struct {
	sessions map[string]*SessionState
	mu       sync.RWMutex
}

// NewSessionManager 创建新的会话管理器
func NewSessionManager() *SessionManager {
	return &SessionManager{
		sessions: make(map[string]*SessionState),
	}
}

// GetOrCreate 获取或创建会话
// 对应 Python before_model_callback 中的 session 初始化逻辑
func (sm *SessionManager) GetOrCreate(sessionID string) *SessionState {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if sessionID == "" {
		sessionID = uuid.New().String()
	}

	session, exists := sm.sessions[sessionID]
	if !exists {
		session = &SessionState{
			SessionID:           sessionID,
			SessionActive:       false,
			ActiveAgent:         "",
			TaskID:              "",
			ConversationHistory: []openai.ChatCompletionMessage{},
			Metadata:            make(map[string]interface{}),
		}
		sm.sessions[sessionID] = session
	}

	return session
}

// Get 获取指定会话
func (sm *SessionManager) Get(sessionID string) (*SessionState, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	session, exists := sm.sessions[sessionID]
	return session, exists
}

// SetActiveAgent 设置当前活跃的 Agent
// 对应 Python send_task 中的 state['agent'] = agent_name
func (sm *SessionManager) SetActiveAgent(sessionID, agentName string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if session, exists := sm.sessions[sessionID]; exists {
		session.ActiveAgent = agentName
		session.SessionActive = true
	}
}

// SetSessionActive 设置会话活跃状态
// 对应 Python send_task 中的 state['session_active'] 逻辑
func (sm *SessionManager) SetSessionActive(sessionID string, active bool) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if session, exists := sm.sessions[sessionID]; exists {
		session.SessionActive = active
	}
}

// AddMessage 添加消息到会话历史
func (sm *SessionManager) AddMessage(sessionID string, message openai.ChatCompletionMessage) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if session, exists := sm.sessions[sessionID]; exists {
		session.ConversationHistory = append(session.ConversationHistory, message)
		
		// 限制历史长度，保留最近 20 条消息（10 轮对话）
		if len(session.ConversationHistory) > 20 {
			session.ConversationHistory = session.ConversationHistory[len(session.ConversationHistory)-20:]
		}
	}
}

// ClearHistory 清空会话历史
func (sm *SessionManager) ClearHistory(sessionID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if session, exists := sm.sessions[sessionID]; exists {
		session.ConversationHistory = []openai.ChatCompletionMessage{}
	}
}

// GetHistory 获取会话历史
func (sm *SessionManager) GetHistory(sessionID string) []openai.ChatCompletionMessage {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	if session, exists := sm.sessions[sessionID]; exists {
		// 返回副本，避免外部修改
		history := make([]openai.ChatCompletionMessage, len(session.ConversationHistory))
		copy(history, session.ConversationHistory)
		return history
	}

	return []openai.ChatCompletionMessage{}
}

// SetTaskID 设置当前任务 ID
func (sm *SessionManager) SetTaskID(sessionID, taskID string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if session, exists := sm.sessions[sessionID]; exists {
		session.TaskID = taskID
	}
}

// ListSessions 列出所有会话 ID
func (sm *SessionManager) ListSessions() []string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	sessions := make([]string, 0, len(sm.sessions))
	for id := range sm.sessions {
		sessions = append(sessions, id)
	}
	return sessions
}

