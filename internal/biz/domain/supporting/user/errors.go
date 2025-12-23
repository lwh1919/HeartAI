package user

import "errors"

var (
	ErrUserNotFound     = errors.New("user not found")
	ErrUserNameRequired = errors.New("user name is required")
	ErrInvalidUserID    = errors.New("invalid user id")
)
