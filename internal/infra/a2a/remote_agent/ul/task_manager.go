package main

import (
	"context"
	"fmt"
	"log"
	"sync"

	common "demo/internal/infra/a2a/go_common"
)

type ULTaskManager struct {
	agent      *ULAgent
	tasks      map[string]*common.Task
	tasksMutex sync.RWMutex
}

func NewULTaskManager(agent *ULAgent) *ULTaskManager {
	return &ULTaskManager{
		agent: agent,
		tasks: make(map[string]*common.Task),
	}
}

func (tm *ULTaskManager) SendTask(ctx context.Context, params common.TaskSendParams) (*common.Task, error) {
	task := &common.Task{
		ID:        params.ID,
		SessionID: params.SessionID,
		Status: common.TaskStatus{
			State: common.TaskStateWorking,
		},
	}
	tm.saveTask(task)

	// Extract query
	query := ""
	if len(params.Message.Parts) > 0 {
		// Simple extraction, assuming text part
		if textPart, ok := params.Message.Parts[0].(map[string]interface{}); ok {
			if text, ok := textPart["text"].(string); ok {
				query = text
			}
		} else if textPart, ok := params.Message.Parts[0].(common.TextPart); ok {
			query = textPart.Text
		}
	}
	if query == "" {
		// Fallback for different structures if necessary, or just string
		query = fmt.Sprintf("%v", params.Message.Parts)
	}

	response, err := tm.agent.Invoke(ctx, query, params.SessionID)
	if err != nil {
		log.Printf("Agent invocation failed: %v", err)
		task.Status.State = common.TaskStateFailed
		task.Status.Message = &common.Message{
			Role: "agent",
			Parts: []interface{}{
				common.TextPart{Type: "text", Text: fmt.Sprintf("Error: %v", err)},
			},
		}
		tm.saveTask(task)
		return task, err
	}

	task.Status.State = common.TaskStateCompleted
	task.Status.Message = &common.Message{
		Role: "agent",
		Parts: []interface{}{
			common.TextPart{Type: "text", Text: response},
		},
	}
	task.Artifacts = []common.Artifact{
		{
			Parts: []interface{}{
				common.TextPart{Type: "text", Text: response},
			},
		},
	}

	tm.saveTask(task)
	return task, nil
}

func (tm *ULTaskManager) saveTask(task *common.Task) {
	tm.tasksMutex.Lock()
	defer tm.tasksMutex.Unlock()
	tm.tasks[task.ID] = task
}

func (tm *ULTaskManager) GetTask(id string) *common.Task {
	tm.tasksMutex.RLock()
	defer tm.tasksMutex.RUnlock()
	return tm.tasks[id]
}
