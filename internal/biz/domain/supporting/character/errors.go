package character

import "fmt"

// 领域错误定义（Character 聚合根相关）
var (
	ErrCharacterNameRequired     = fmt.Errorf("character name is required")
	ErrCharacterCreatorRequired  = fmt.Errorf("character creator is required")
	ErrInvalidLanguage           = fmt.Errorf("invalid language: must be zh or en")
	ErrInvalidAIConfig           = fmt.Errorf("invalid AI config")
	ErrCharacterAlreadyDeleted   = fmt.Errorf("character already deleted")
	ErrCharacterNotDeleted       = fmt.Errorf("character not deleted")
	ErrCharacterNotFound         = fmt.Errorf("character not found")
	ErrCharacterPermissionDenied = fmt.Errorf("permission denied: not the owner")
)
