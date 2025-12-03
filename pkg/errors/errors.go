package errors

import "fmt"

// AppError 应用错误类型
type AppError struct {
	Code    string // 错误码
	Message string // 错误消息
	Err     error  // 底层错误
}

// Error 实现 error 接口
func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("[%s] %s", e.Code, e.Message)
}

// Unwrap 返回底层错误
func (e *AppError) Unwrap() error {
	return e.Err
}

// New 创建新的应用错误
func New(code, message string) *AppError {
	return &AppError{
		Code:    code,
		Message: message,
	}
}

// Wrap 包装错误
func Wrap(err error, code, message string) *AppError {
	return &AppError{
		Code:    code,
		Message: message,
		Err:     err,
	}
}

// 预定义的错误类型
var (
	// 通用错误
	ErrInternal       = New("INTERNAL_ERROR", "内部错误")
	ErrNotFound       = New("NOT_FOUND", "资源不存在")
	ErrInvalidInput   = New("INVALID_INPUT", "输入参数无效")
	ErrUnauthorized   = New("UNAUTHORIZED", "未授权")
	ErrForbidden      = New("FORBIDDEN", "禁止访问")
	ErrConflict       = New("CONFLICT", "资源冲突")
	ErrTooManyRequest = New("TOO_MANY_REQUEST", "请求过于频繁")

	// 数据库错误
	ErrDatabaseConnection = New("DB_CONNECTION_ERROR", "数据库连接失败")
	ErrDatabaseQuery      = New("DB_QUERY_ERROR", "数据库查询失败")
	ErrDatabaseNotFound   = New("DB_NOT_FOUND", "数据库记录不存在")

	// WebSocket 错误
	ErrWebSocketUpgrade = New("WS_UPGRADE_ERROR", "WebSocket 升级失败")
	ErrWebSocketClosed  = New("WS_CLOSED", "WebSocket 连接已关闭")
	ErrWebSocketRead    = New("WS_READ_ERROR", "WebSocket 读取失败")
	ErrWebSocketWrite   = New("WS_WRITE_ERROR", "WebSocket 写入失败")

	// Pipeline 错误
	ErrASRFailed = New("ASR_FAILED", "语音识别失败")
	ErrLLMFailed = New("LLM_FAILED", "语言模型处理失败")
	ErrTTSFailed = New("TTS_FAILED", "语音合成失败")
	ErrVLMFailed = New("VLM_FAILED", "视觉理解失败")

	// 业务错误
	ErrCharacterNotFound = New("CHARACTER_NOT_FOUND", "角色不存在")
	ErrMemoryNotFound    = New("MEMORY_NOT_FOUND", "记忆不存在")
	ErrUserNotFound      = New("USER_NOT_FOUND", "用户不存在")
)
