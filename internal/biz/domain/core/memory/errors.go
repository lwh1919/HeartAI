package memory

import "fmt"

// 领域错误定义（Memory 聚合根相关）
var (
	ErrInvalidUser      = fmt.Errorf("invalid user: user_id cannot be nil")
	ErrInvalidCharacter = fmt.Errorf("invalid character: character_id cannot be nil")
	ErrMemoryTooLarge   = fmt.Errorf("memory too large: exceeds size limit")
)
