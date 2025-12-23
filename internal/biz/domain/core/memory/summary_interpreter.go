package memory

import "strings"

// SummaryInterpreter 摘要解释器（领域服务）
// 职责：解释 LLM 返回的摘要结果的业务语义
// 原则：业务规则在领域层，定义"什么样的结果值得记忆"
type SummaryInterpreter struct{}

// NewSummaryInterpreter 创建摘要解释器
func NewSummaryInterpreter() *SummaryInterpreter {
	return &SummaryInterpreter{}
}

// InterpretSummaryResult 解释摘要结果（业务规则）
// 业务规则：
// 1. "N/A" 表示 LLM 认为对话不值得记忆
// 2. 空字符串表示没有内容可记忆
// 3. 其他情况表示有效的摘要内容
//
// 返回值：
//   - summary: 有效的摘要内容（如果 shouldSkip = true，则为空字符串）
//   - shouldSkip: 是否应该跳过记忆（true = 不值得记忆）
func (si *SummaryInterpreter) InterpretSummaryResult(llmResult string) (summary string, shouldSkip bool) {
	// 业务规则 1: "N/A" 表示 LLM 认为对话不值得记忆
	// 这是与 LLM Prompt 约定的特殊标记
	if llmResult == "N/A" {
		return "", true
	}

	// 业务规则 2: 空结果表示没有内容可记忆
	trimmed := strings.TrimSpace(llmResult)
	if trimmed == "" {
		return "", true
	}

	// 有效的摘要：值得记忆
	return trimmed, false
}

// ConsolidationFailurePolicy 记忆整合失败策略（领域规则）
type ConsolidationFailurePolicy struct{}

// NewConsolidationFailurePolicy 创建整合失败策略
func NewConsolidationFailurePolicy() *ConsolidationFailurePolicy {
	return &ConsolidationFailurePolicy{}
}

// ShouldPreserveOnFailure 整合失败时是否保留原记忆（业务规则）
// 业务规则：整合失败时保留原记忆，防止记忆丢失
// 返回 true = 保留原记忆（安全策略）
func (p *ConsolidationFailurePolicy) ShouldPreserveOnFailure() bool {
	return true // 业务规则：失败时保护现有记忆，不冒险清空
}
