// Package common 提供 A2A 协议的常量定义
package common

const (
	// AgentCardPath Agent Card 的标准路径
	AgentCardPath = "/.well-known/agent.json"

	// JSON-RPC 方法名
	MethodTasksSend          = "tasks/send"          // 发送任务（同步）
	MethodTasksSendSubscribe = "tasks/sendSubscribe" // 发送任务（流式）
	MethodTasksGet           = "tasks/get"           // 获取任务
	MethodTasksCancel        = "tasks/cancel"        // 取消任务

	// HTTP Headers
	ContentTypeJSON = "application/json"
	ContentTypeSSE  = "text/event-stream"

	// JSONRPC 版本
	JSONRPCVersion = "2.0"
)
