package user

import "errors"

var (
	ErrDuplicateEmail = errors.New("user already exists with this email")
	ErrNotFound       = errors.New("user with password credentials not found")
)
