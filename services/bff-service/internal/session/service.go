package session

import (
	"context"
	"fmt"
	"time"

	"github.com/Marvin348/bff-service/internal/security"
	"github.com/Marvin348/trest/packages/secretcrypto"
	"golang.org/x/oauth2"
)

type Service struct {
	repo          *Repository
	encryptionKey []byte
	keyID         string
}

func NewService(repo *Repository, encryptionKey []byte, keyID string) *Service {
	return &Service{
		repo:          repo,
		encryptionKey: encryptionKey,
		keyID:         keyID,
	}
}

const bffSessionTTL = 7 * 24 * time.Hour

func (s *Service) Create(ctx context.Context,
	token *oauth2.Token) (*CreateResult, error) {
	sessionID, err := security.GenerateRandomToken()
	if err != nil {
		return nil, fmt.Errorf("generate random token: %w", err)
	}

	encryptedAccessToken, err := secretcrypto.Encrypt(
		token.AccessToken,
		[]byte(s.encryptionKey),
		s.keyID,
		[]byte(bffSessionKey(sessionID)+":access_token"),
	)
	if err != nil {
		return nil, fmt.Errorf("encrypt access token: %w", err)
	}

	var encryptedRefreshToken *secretcrypto.EncryptedValue

	if token.RefreshToken != "" {
		encrypted, err := secretcrypto.Encrypt(
			token.RefreshToken,
			s.encryptionKey,
			s.keyID,
			[]byte(bffSessionKey(sessionID)+":refresh_token"),
		)
		if err != nil {
			return nil, fmt.Errorf("encrypt refresh token: %w", err)
		}

		encryptedRefreshToken = &encrypted
	}

	now := time.Now().UTC()
	expiresAt := now.Add(bffSessionTTL)

	session := Session{
		AccessToken:    encryptedAccessToken,
		RefreshToken:   encryptedRefreshToken,
		TokenType:      token.TokenType,
		TokenExpiresAt: token.Expiry,
		CreatedAt:      now,
		ExpiresAt:      expiresAt,
	}

	err = s.repo.Save(ctx, sessionID, session, bffSessionTTL)
	if err != nil {
		return nil, err
	}

	return &CreateResult{
		SessionID: sessionID,
		ExpiresAt: session.ExpiresAt,
	}, nil
}
