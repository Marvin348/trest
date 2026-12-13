package user

import "errors"

var (
	ErrDuplicateEmail = errors.New("user already exists with this email")
	ErrUserNotFound       = errors.New("user not found")
)
