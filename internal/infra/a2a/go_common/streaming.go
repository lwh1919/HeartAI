// Package common 提供流式响应支持（使用 r3labs/sse 库）
package common

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/r3labs/sse/v2"
)

// StreamEvent SSE 事件
type StreamEvent struct {
	Data  string
	Event string
	ID    string
}

// SendTaskStreamingResponse 流式任务响应（对应 Python 的 SendTaskStreamingResponse）
type SendTaskStreamingResponse struct {
	JSONRPC string                 `json:"jsonrpc"`
	ID      int                    `json:"id"`
	Result  map[string]interface{} `json:"result"` // 可能是 TaskStatusUpdateEvent 或 TaskArtifactUpdateEvent
	Error   *RPCError              `json:"error"`  // 错误响应
}

// SendTaskStreaming 发送任务（流式模式 - 使用专业 SSE 库）
//
// 该方法使用 r3labs/sse 库实现真正的实时流式响应，
// 类似于 Python 的 httpx_sse 库
//
// 参数:
//   - params: 任务参数
//   - callback: 每次收到事件时调用的回调函数
//
// 返回:
//   - *Task: 最终任务结果
//   - error: 如果发送或处理失败，返回错误
func (c *A2AClient) SendTaskStreaming(params TaskSendParams, callback func(event *SendTaskStreamingResponse)) (*Task, error) {
	// 构造 JSON-RPC 请求
	request := JSONRPCRequest{
		JSONRPC: JSONRPCVersion,
		ID:      1,
		Method:  MethodTasksSendSubscribe, // "tasks/sendSubscribe"
		Params:  params,
	}

	// 序列化为 JSON
	jsonData, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// 创建 HTTP 请求
	req, err := http.NewRequest("POST", c.BaseURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", ContentTypeJSON)
	req.Header.Set("Accept", ContentTypeSSE)

	// 🔥 使用 HTTP POST + EventStreamReader 解析 SSE 流
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	client := &http.Client{Timeout: 0}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send streaming request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("unexpected status code %d: %s", resp.StatusCode, string(body))
	}

	reader := sse.NewEventStreamReader(resp.Body, 65536)

	for {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("streaming timeout")
		default:
			eventData, err := reader.ReadEvent()
			if err != nil {
				if err == io.EOF {
					goto DONE
				}
				return nil, fmt.Errorf("SSE stream error: %w", err)
			}

			// 去掉 "data: " 前缀
			eventDataStr := string(eventData)
			if strings.HasPrefix(eventDataStr, "data: ") {
				eventData = []byte(strings.TrimPrefix(eventDataStr, "data: "))
			}

			// ✅ 符合 A2A 协议：解析完整的 JSON-RPC 2.0 响应
			var streamResponse SendTaskStreamingResponse
			if err := json.Unmarshal(eventData, &streamResponse); err != nil {
				continue
			}

			// 检查 JSON-RPC 错误
			if streamResponse.Error != nil {
				errMsg := streamResponse.Error.Message
				if idx := strings.Index(errMsg, "\n"); idx > 0 {
					errMsg = errMsg[:idx]
				}
				if len(errMsg) > 200 {
					errMsg = errMsg[:200] + "..."
				}
				fmt.Printf("⚠️ Agent 错误: %s\n", errMsg)
				goto DONE
			}

			// 调用回调
			if callback != nil {
				callback(&streamResponse)
			}

			// 检查是否完成（从 Result 中提取 final 字段）
			if streamResponse.Result != nil {
				if final, ok := streamResponse.Result["final"].(bool); ok && final {
					goto DONE
				}
			}
		}
	}

DONE:
	return c.GetTask(params.ID)
}
