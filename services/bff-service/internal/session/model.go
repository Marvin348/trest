package session

import (
	"time"

	"github.com/Marvin348/trest/packages/secretcrypto"
)

type Session struct {
	AccessToken    secretcrypto.EncryptedValue  `json:"access_token"`
	RefreshToken   *secretcrypto.EncryptedValue `json:"refresh_token,omitempty"`
	TokenType      string                       `json:"token_type"`
	TokenExpiresAt time.Time                    `json:"token_expires_at"`
	CreatedAt      time.Time                    `json:"created_at"`
	ExpiresAt      time.Time                    `json:"expires_at"`
}

type CreateResult struct {
	SessionID string
	ExpiresAt time.Time
}
