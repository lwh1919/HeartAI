package dialogue

// DialogueStatus 对话状态值对象
// 符合 DDD 设计：值对象是不可变的，用于表示状态
type DialogueStatus string

const (
	// DialogueStatusActive 进行中
	DialogueStatusActive DialogueStatus = "active"

	// DialogueStatusEnded 已结束
	DialogueStatusEnded DialogueStatus = "ended"

	// DialogueStatusError 异常状态
	DialogueStatusError DialogueStatus = "error"
)

// IsValid 检查状态是否有效
func (s DialogueStatus) IsValid() bool {
	switch s {
	case DialogueStatusActive, DialogueStatusEnded, DialogueStatusError:
		return true
	default:
		return false
	}
}

// String 返回状态的字符串表示
func (s DialogueStatus) String() string {
	return string(s)
}
