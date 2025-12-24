// Package main 提供 OpenAI Function Calling 工具定义和执行
package multiagent

import (
	"context"
	"encoding/json"
	"fmt"

	common "demo/internal/infra/a2a/go_common"

	"github.com/google/uuid"
	"github.com/sashabaranov/go-openai"
)

// GetToolDefinitions 获取所有工具定义
// 对应 Python HostAgent.create_agent 中的 tools 列表
func GetToolDefinitions() []openai.Tool {
	return []openai.Tool{
		{
			Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        "list_remote_agents",
				Description: "List the available remote agents you can use to delegate the task",
				Parameters: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{},
				},
			},
		},
		{Type: openai.ToolTypeFunction,
			Function: &openai.FunctionDefinition{
				Name:        "send_task",
				Description: "Send a task to a specific remote agent. This will delegate the task to the agent and return the result.",
				Parameters: map[string]interface{}{
					"type": "object",
					"properties": map[string]interface{}{
						"agent_name": map[string]interface{}{
							"type":        "string",
							"description": "The name of the agent to send the task to",
						},
						"message": map[string]interface{}{
							"type":        "string",
							"description": "The message or task to send to the agent",
						},
						"output_modes": map[string]interface{}{
							"type":        "array",
							"items":       map[string]interface{}{"type": "string"},
							"description": "The accepted output modes (e.g., text, text/plain, image/png)",
						},
					},
					"required": []string{"agent_name", "message"},
				},
			},
		},
	}
}

// ExecuteTool 执行指定的工具调用
// 对应 Python HostAgent 中的 list_remote_agents 和 send_task 方法
func ExecuteTool(ctx context.Context, toolCall openai.ToolCall, remoteManager *RemoteAgentManager, sessionManager *SessionManager, sessionID string) (string, error) {
	switch toolCall.Function.Name {
	case "list_remote_agents":
		return executeListRemoteAgents(remoteManager)
	case "send_task":
		return executeSendTask(ctx, toolCall.Function.Arguments, remoteManager, sessionManager, sessionID)
	default:
		return "", fmt.Errorf("unknown tool: %s", toolCall.Function.Name)
	}
}

// executeListRemoteAgents 执行列出 Remote Agents 工具
// 对应 Python HostAgent.list_remote_agents
func executeListRemoteAgents(remoteManager *RemoteAgentManager) (string, error) {
	agents := remoteManager.ListAgents()

	if len(agents) == 0 {
		return "[]", nil
	}

	result, err := json.Marshal(agents)
	if err != nil {
		return "", fmt.Errorf("failed to marshal agents: %w", err)
	}

	return string(result), nil
}

// executeSendTask 执行发送任务给 Remote Agent
// 对应 Python HostAgent.send_task
func executeSendTask(ctx context.Context, argsJSON string, remoteManager *RemoteAgentManager, sessionManager *SessionManager, sessionID string) (string, error) {
	// 1. 解析参数
	var args struct {
		AgentName   string   `json:"agent_name"`
		Message     string   `json:"message"`
		OutputModes []string `json:"output_modes"`
	}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return "", fmt.Errorf("failed to parse arguments: %w", err)
	}

	if args.AgentName == "" {
		return "", fmt.Errorf("agent_name is required")
	}
	if args.Message == "" {
		return "", fmt.Errorf("message is required")
	}

	// 2. 检查 Agent 是否存在
	agent, err := remoteManager.GetAgent(args.AgentName)
	if err != nil {
		return "", fmt.Errorf("agent not found: %w", err)
	}

	// 3. 生成或获取 task ID
	session := sessionManager.GetOrCreate(sessionID)
	taskID := session.TaskID
	if taskID == "" {
		taskID = uuid.New().String()
		sessionManager.SetTaskID(sessionID, taskID)
	}

	// 4. 设置活跃 Agent (对应 Python state['agent'] = agent_name)
	sessionManager.SetActiveAgent(sessionID, args.AgentName)

	// 5. 发送任务
	task, err := remoteManager.SendTask(ctx, args.AgentName, args.Message, sessionID, taskID, args.OutputModes)
	if err != nil {
		return "", fmt.Errorf("failed to send task: %w", err)
	}

	// 6. 处理任务状态 (对应 Python 的状态处理逻辑)
	sessionActive := true
	switch task.Status.State {
	case common.TaskStateCompleted, common.TaskStateCanceled, common.TaskStateFailed:
		sessionActive = false
	case common.TaskStateInputRequired:
		// INPUT_REQUIRED 需要继续会话
		sessionActive = true
	}
	sessionManager.SetSessionActive(sessionID, sessionActive)

	// 7. 处理特殊状态
	if task.Status.State == common.TaskStateCanceled {
		return "", fmt.Errorf("agent %s task %s is cancelled", args.AgentName, task.ID)
	}
	if task.Status.State == common.TaskStateFailed {
		return "", fmt.Errorf("agent %s task %s failed", args.AgentName, task.ID)
	}

	// 8. 提取响应内容 (对应 Python convert_parts 逻辑)
	response := extractTaskResponse(task, agent.Card.Name)

	return response, nil
}

// extractTaskResponse 从 Task 中提取响应内容
// 对应 Python convert_parts 函数
func extractTaskResponse(task *common.Task, agentName string) string {
	var parts []string

	// 从 task.status.message 提取
	if task.Status.Message != nil {
		for _, part := range task.Status.Message.Parts {
			text := extractPartText(part)
			if text != "" {
				parts = append(parts, text)
			}
		}
	}

	// 从 task.artifacts 提取
	if len(task.Artifacts) > 0 {
		for _, artifact := range task.Artifacts {
			for _, part := range artifact.Parts {
				text := extractPartText(part)
				if text != "" {
					parts = append(parts, text)
				}
			}
		}
	}

	// 如果没有内容，返回默认消息
	if len(parts) == 0 {
		return fmt.Sprintf("[Agent %s completed the task]", agentName)
	}

	// 合并所有部分
	result := ""
	for i, p := range parts {
		result += p
		if i < len(parts)-1 {
			result += "\n"
		}
	}

	return result
}

// extractPartText 从 Part 中提取文本内容
func extractPartText(part interface{}) string {
	// 处理 TextPart
	if textPart, ok := part.(common.TextPart); ok {
		return textPart.Text
	}

	// 处理 DataPart
	if dataPart, ok := part.(common.DataPart); ok {
		dataJSON, _ := json.Marshal(dataPart.Data)
		return string(dataJSON)
	}

	// 处理 ImagePart (如果有)
	if imagePart, ok := part.(map[string]interface{}); ok {
		if partType, ok := imagePart["type"].(string); ok {
			switch partType {
			case "image":
				if image, ok := imagePart["image"].(map[string]interface{}); ok {
					if mimeType, ok := image["mimeType"].(string); ok {
						return fmt.Sprintf("[Image: %s]", mimeType)
					}
				}
			}
		}
	}

	// 处理 map 格式 (JSON 反序列化后)
	if partMap, ok := part.(map[string]interface{}); ok {
		if partType, ok := partMap["type"].(string); ok {
			switch partType {
			case "text":
				if text, ok := partMap["text"].(string); ok {
					return text
				}
			case "text/plain":
				if text, ok := partMap["text"].(string); ok {
					return text
				}
			case "data":
				// DataPart 返回 JSON 表示
				if data, ok := partMap["data"]; ok {
					dataJSON, _ := json.Marshal(data)
					return string(dataJSON)
				}
			case "file":
				// FilePart 返回文件名和类型
				if file, ok := partMap["file"].(map[string]interface{}); ok {
					name := "unknown"
					mimeType := "unknown"
					if n, ok := file["name"].(string); ok {
						name = n
					}
					if mt, ok := file["mimeType"].(string); ok {
						mimeType = mt
					}
					return fmt.Sprintf("[File: %s (%s)]", name, mimeType)
				}
			case "image/png":
				// 处理 PNG 图像
				return "[Image: image/png]"
			case "image/jpeg":
				// 处理 JPEG 图像
				return "[Image: image/jpeg]"
			case "image/gif":
				// 处理 GIF 图像
				return "[Image: image/gif]"
			default:
				// 处理其他类型
				return fmt.Sprintf("[Part: %s]", partType)
			}
		}
	}

	return ""
}
