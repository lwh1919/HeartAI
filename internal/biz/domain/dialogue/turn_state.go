package dialogue

// TurnState 对话轮次状态值对象
// 符合 DDD 设计：值对象是不可变的，用于表示状态
type TurnState string

const (
	// TurnStatePending 等待处理
	TurnStatePending TurnState = "pending"

	// TurnStateProcessing 处理中（ASR → LLM → TTS）
	TurnStateProcessing TurnState = "processing"

	// TurnStateCompleted 已完成
	TurnStateCompleted TurnState = "completed"

	// TurnStateInterrupted 已打断
	TurnStateInterrupted TurnState = "interrupted"
)

// IsValid 检查状态是否有效
func (s TurnState) IsValid() bool {
	switch s {
	case TurnStatePending, TurnStateProcessing, TurnStateCompleted, TurnStateInterrupted:
		return true
	default:
		return false
	}
}

// String 返回状态的字符串表示
func (s TurnState) String() string {
	return string(s)
}
