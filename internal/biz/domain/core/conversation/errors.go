package conversation

import "errors"

// 领域错误定义
var (
	// Session 相关错误
	ErrSessionNotActive = errors.New("session is not active")
)
