package dialogue

import "github.com/google/uuid"

// ITurnContext Turn 的只读上下文接口（供基础设施层使用）
// 原则：基础设施层只能读取输入参数，不能修改状态
type ITurnContext interface {
	// ID 获取 Turn ID
	ID() uuid.UUID

	// AudioURL 获取音频 URL
	AudioURL() string

	// ImageURL 获取图像 URL
	ImageURL() string

	// UserInput 获取用户文本输入
	UserInput() string
}

// 确保 Turn 实现了 ITurnContext 接口
// Turn 已经有这些方法，无需修改实现
var _ ITurnContext = (*Turn)(nil)
