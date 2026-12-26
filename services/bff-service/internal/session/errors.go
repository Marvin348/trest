package session

import "errors"

var (
	ErrSessionNotFound = errors.New("Bff session not found")
	ErrSessionExpired  = errors.New("Bff session expired")
	ErrAccessTokenExpired = errors.New("Bff access token expired")
	ErrRefreshTokenNotFound = errors.New("Refresh token not found")
)
