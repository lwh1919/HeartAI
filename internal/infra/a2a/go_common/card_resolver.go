// Package common 提供 Agent Card 解析功能
package common

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// CardResolver Agent Card 解析器
// 用于从 Agent 服务器获取 Agent Card（Agent 的自描述信息）
type CardResolver struct {
	BaseURL string
	client  *http.Client
}

// NewCardResolver 创建一个新的 Agent Card 解析器
//
// 参数:
//   - baseURL: Agent 的基础 URL，例如 "http://localhost:10000"
//
// 返回:
//   - *CardResolver: 解析器实例
func NewCardResolver(baseURL string) *CardResolver {
	return &CardResolver{
		BaseURL: baseURL,
		client: &http.Client{
			Timeout: 10 * time.Second, // 设置 10 秒超时
		},
	}
}

// GetAgentCard 获取 Agent Card
//
// 该方法会向 Agent 服务器发送 GET 请求到标准路径 /.well-known/agent.json
// 来获取 Agent 的自描述信息（名称、能力、技能等）
//
// 返回:
//   - *AgentCard: Agent Card 对象
//   - error: 如果获取或解析失败，返回错误
//
// 示例:
//
//	resolver := NewCardResolver("http://localhost:10000")
//	card, err := resolver.GetAgentCard()
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Printf("Agent Name: %s\n", card.Name)
func (r *CardResolver) GetAgentCard() (*AgentCard, error) {
	// 构造 Agent Card URL
	// 标准路径: /.well-known/agent.json
	url := r.BaseURL + AgentCardPath

	// 发送 GET 请求
	resp, err := r.client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch agent card from %s: %w", url, err)
	}
	defer resp.Body.Close()

	// 检查 HTTP 状态码
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("unexpected status code %d from %s: %s", resp.StatusCode, url, string(body))
	}

	// 读取响应体
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// 解析 JSON 为 AgentCard 结构
	var card AgentCard
	if err := json.Unmarshal(body, &card); err != nil {
		return nil, fmt.Errorf("failed to parse agent card JSON: %w", err)
	}

	return &card, nil
}
