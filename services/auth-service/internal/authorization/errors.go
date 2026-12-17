package authorization

import "errors"

var (
	ErrClientNotFound              = errors.New("client not found")
	ErrLoginRequired               = errors.New("login required")
	ErrInvalidPendingAuthorization = errors.New("invalid or expired pending authorization")
)
