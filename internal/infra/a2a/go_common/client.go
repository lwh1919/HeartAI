// Package common 提供 A2A 客户端实现
package common

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// A2AClient A2A 协议客户端
// 用于与 A2A Agent 服务器进行通信
type A2AClient struct {
	AgentCard *AgentCard   // Agent 的名片信息
	BaseURL   string       // Agent 的基础 URL
	client    *http.Client // HTTP 客户端
}

// NewA2AClient 创建一个新的 A2A 客户端
//
// 参数:
//   - card: Agent Card 对象，包含 Agent 的 URL 和能力信息
//
// 返回:
//   - *A2AClient: 客户端实例
//
// 示例:
//
//	resolver := NewCardResolver("http://localhost:10000")
//	card, _ := resolver.GetAgentCard()
//	client := NewA2AClient(card)
func NewA2AClient(card *AgentCard) *A2AClient {
	return &A2AClient{
		AgentCard: card,
		BaseURL:   card.URL,
		client: &http.Client{
			Timeout: 60 * time.Second, // 设置 60 秒超时
		},
	}
}

// SendTask 发送任务到 Agent（同步模式）
//
// 该方法会构造 JSON-RPC 2.0 请求，发送任务到 Agent，
// 并等待 Agent 处理完成后返回结果。
//
// 参数:
//   - params: 任务参数，包含任务 ID、会话 ID、消息等
//
// 返回:
//   - *Task: 任务结果
//   - error: 如果发送或处理失败，返回错误
//
// 示例:
//
//	params := TaskSendParams{
//	    ID:        "task-001",
//	    SessionID: "session-abc",
//	    Message: Message{
//	        Role: "user",
//	        Parts: []interface{}{
//	            TextPart{Type: "text", Text: "Hello"},
//	        },
//	    },
//	}
//	task, err := client.SendTask(params)
func (c *A2AClient) SendTask(params TaskSendParams) (*Task, error) {
	// 构造 JSON-RPC 2.0 请求
	request := JSONRPCRequest{
		JSONRPC: JSONRPCVersion, // "2.0"
		ID:      1,
		Method:  MethodTasksSend, // "tasks/send"
		Params:  params,
	}

	// 序列化为 JSON
	jsonData, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// 发送 POST 请求到 Agent
	resp, err := c.client.Post(
		c.BaseURL,
		ContentTypeJSON,
		bytes.NewBuffer(jsonData),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to send request to %s: %w", c.BaseURL, err)
	}
	defer resp.Body.Close()

	// 读取响应体
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// 解析 JSON-RPC 响应
	var response SendTaskResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to parse response JSON: %w", err)
	}

	// 检查是否有 RPC 错误
	if response.Error != nil {
		return nil, fmt.Errorf("RPC error (code %d): %s", response.Error.Code, response.Error.Message)
	}

	// 返回任务结果
	return response.Result, nil
}

// GetTask 获取任务状态
//
// 参数:
//   - taskID: 任务 ID
//
// 返回:
//   - *Task: 任务对象
//   - error: 如果获取失败，返回错误
func (c *A2AClient) GetTask(taskID string) (*Task, error) {
	// 构造请求参数
	params := map[string]interface{}{
		"id": taskID,
	}

	// 构造 JSON-RPC 请求
	request := JSONRPCRequest{
		JSONRPC: JSONRPCVersion,
		ID:      1,
		Method:  MethodTasksGet,
		Params:  params,
	}

	// 序列化并发送请求
	jsonData, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	resp, err := c.client.Post(
		c.BaseURL,
		ContentTypeJSON,
		bytes.NewBuffer(jsonData),
	)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}
	defer resp.Body.Close()

	// 解析响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	var response SendTaskResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if response.Error != nil {
		return nil, fmt.Errorf("RPC error: %s", response.Error.Message)
	}

	return response.Result, nil
}
