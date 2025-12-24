// Package common 提供 A2A 协议的核心数据结构
package common

import "time"

// ==================== 任务状态枚举 ====================
// TaskState 表示任务的当前状态
type TaskState string

const (
	// TaskStateSubmitted 任务已提交
	TaskStateSubmitted TaskState = "submitted"
	// TaskStateWorking 任务正在处理
	TaskStateWorking TaskState = "working"
	// TaskStateInputRequired 需要用户输入
	TaskStateInputRequired TaskState = "input-required"
	// TaskStateCompleted 任务已完成
	TaskStateCompleted TaskState = "completed"
	// TaskStateCanceled 任务已取消
	TaskStateCanceled TaskState = "canceled"
	// TaskStateFailed 任务失败
	TaskStateFailed TaskState = "failed"
)

// ==================== Part 类型（消息部分）====================

// TextPart 文本部分
type TextPart struct {
	Type string `json:"type"` // "text"
	Text string `json:"text"`
}

// FilePart 文件部分
type FilePart struct {
	Type string      `json:"type"` // "file"
	File FileContent `json:"file"`
}

// FileContent 文件内容
type FileContent struct {
	Name     string `json:"name"`
	MimeType string `json:"mimeType,omitempty"`
	Bytes    string `json:"bytes"` // Base64 编码
}

// DataPart 数据部分
type DataPart struct {
	Type string                 `json:"type"` // "data"
	Data map[string]interface{} `json:"data"`
}

// ==================== Message（消息）====================

// Message 表示一条消息，可以包含多个 Part
type Message struct {
	Role     string                 `json:"role"`  // "user" or "agent"
	Parts    []interface{}          `json:"parts"` // TextPart, FilePart, DataPart
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

// ==================== TaskStatus（任务状态）====================

// TaskStatus 任务状态信息
type TaskStatus struct {
	State   TaskState `json:"state"`
	Message *Message  `json:"message,omitempty"`
}

// ==================== Artifact（工件）====================

// Artifact 任务产生的工件（结果）
type Artifact struct {
	Parts  []interface{} `json:"parts"`
	Index  int           `json:"index,omitempty"`
	Append bool          `json:"append,omitempty"`
}

// ==================== Task（任务）====================

// Task 表示一个完整的任务
type Task struct {
	ID        string     `json:"id"`
	SessionID string     `json:"sessionId,omitempty"`
	Status    TaskStatus `json:"status"`
	Artifacts []Artifact `json:"artifacts,omitempty"`
	History   []Message  `json:"history,omitempty"`
	CreatedAt time.Time  `json:"createdAt,omitempty"`
	UpdatedAt time.Time  `json:"updatedAt,omitempty"`
}

// ==================== PushNotificationConfig（推送通知配置）====================

// AuthenticationInfo 推送通知认证信息
type AuthenticationInfo struct {
	Schemes []string `json:"schemes"`
}

// PushNotificationConfig 推送通知配置
type PushNotificationConfig struct {
	URL            string             `json:"url"`
	Authentication AuthenticationInfo `json:"authentication"`
}

// ==================== TaskSendParams（发送任务参数）====================

// TaskSendParams 发送任务时的参数
type TaskSendParams struct {
	ID                  string                  `json:"id"`
	SessionID           string                  `json:"sessionId,omitempty"`
	Message             Message                 `json:"message"`
	AcceptedOutputModes []string                `json:"acceptedOutputModes,omitempty"`
	PushNotification    *PushNotificationConfig `json:"pushNotification,omitempty"` // A2A 协议要求的顶层字段
	HistoryLength       int                     `json:"historyLength,omitempty"`
	Metadata            map[string]interface{}  `json:"metadata,omitempty"`
}

// ==================== Agent Card（Agent 名片）====================

// AgentCapabilities Agent 的能力声明
type AgentCapabilities struct {
	Streaming         bool `json:"streaming"`
	PushNotifications bool `json:"pushNotifications"`
}

// AgentSkill Agent 的技能描述
type AgentSkill struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags,omitempty"`
	Examples    []string `json:"examples,omitempty"`
}

// AgentCard Agent 的名片（自描述信息）
type AgentCard struct {
	Name               string            `json:"name"`
	Description        string            `json:"description"`
	URL                string            `json:"url"`
	Version            string            `json:"version,omitempty"`
	DefaultInputModes  []string          `json:"defaultInputModes,omitempty"`
	DefaultOutputModes []string          `json:"defaultOutputModes,omitempty"`
	Capabilities       AgentCapabilities `json:"capabilities"`
	Skills             []AgentSkill      `json:"skills,omitempty"`
}

// ==================== JSON-RPC 2.0 ====================

// JSONRPCRequest JSON-RPC 2.0 请求
type JSONRPCRequest struct {
	JSONRPC string      `json:"jsonrpc"` // "2.0"
	ID      interface{} `json:"id"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params"`
}

// JSONRPCResponse JSON-RPC 2.0 响应
type JSONRPCResponse struct {
	JSONRPC string      `json:"jsonrpc"` // "2.0"
	ID      interface{} `json:"id"`
	Result  interface{} `json:"result,omitempty"`
	Error   *RPCError   `json:"error,omitempty"`
}

// RPCError JSON-RPC 错误信息
type RPCError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// ==================== SendTaskResponse ====================

// SendTaskResponse tasks/send 方法的响应
type SendTaskResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      int       `json:"id"`
	Result  *Task     `json:"result,omitempty"`
	Error   *RPCError `json:"error,omitempty"`
}
