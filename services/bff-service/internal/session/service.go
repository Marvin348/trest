package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Marvin348/bff-service/internal/security"
	"github.com/Marvin348/trest/packages/secretcrypto"
	"golang.org/x/oauth2"
	"golang.org/x/sync/singleflight"
)

type TokenRefresher interface {
	RefreshToken(ctx context.Context, refreshToken string) (*oauth2.Token, error)
	RevokeToken(ctx context.Context, token string, tokenTypeHint string) error
}

type Service struct {
	repo          *Repository
	client        TokenRefresher
	refreshGroup  singleflight.Group
	encryptionKey []byte
	keyID         string
}

func NewService(repo *Repository, client TokenRefresher,
	encryptionKey []byte, keyID string) *Service {
	return &Service{
		repo:          repo,
		client:        client,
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

func (s *Service) Logout(ctx context.Context, sessionID string) error {
	sess, err := s.repo.GetByID(ctx, sessionID)
	if errors.Is(err, ErrSessionNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get bff session: %w", err)
	}

	var refreshErr error

	if sess.RefreshToken != nil {
		refreshErr = s.revokeSessionToken(
			ctx, sessionID, *sess.RefreshToken, "refresh_token",
		)
	}

	accessErr := s.revokeSessionToken(
		ctx, sessionID, sess.AccessToken, "access_token",
	)

	deleteErr := s.repo.Delete(ctx, sessionID)

	return errors.Join(refreshErr, accessErr, deleteErr)
}

func (s *Service) GetAccessToken(ctx context.Context, sessionID string) (string, error) {
	sess, err := s.repo.GetByID(ctx, sessionID)
	if err != nil {
		return "", fmt.Errorf("get bff session: %w", err)
	}

	now := time.Now().UTC()

	if !now.Before(sess.ExpiresAt) {
		return "", ErrSessionExpired
	}

	if !now.Before(sess.TokenExpiresAt) {
		result, err, _ := s.refreshGroup.Do(
			sessionID,
			func() (any, error) {
				return s.refreshAccessToken(ctx, sessionID)
			},
		)
		if err != nil {
			return "", err
		}

		return result.(string), nil
	}

	decryptedAccesstoken, err := secretcrypto.Decrypt(
		sess.AccessToken,
		[]byte(s.encryptionKey),
		[]byte(bffSessionKey(sessionID)+":access_token"),
	)
	if err != nil {
		return "", fmt.Errorf("decrypt access token: %w", err)
	}

	return decryptedAccesstoken, nil
}

func (s *Service) refreshAccessToken(
	ctx context.Context,
	sessionID string,
) (string, error) {
	sess, err := s.repo.GetByID(ctx, sessionID)
	if err != nil {
		return "", fmt.Errorf("get bff session: %w", err)
	}

	now := time.Now().UTC()

	if !now.Before(sess.ExpiresAt) {
		return "", ErrSessionExpired
	}

	if now.Before(sess.TokenExpiresAt) {
		accessToken, err := secretcrypto.Decrypt(
			sess.AccessToken,
			[]byte(s.encryptionKey),
			[]byte(bffSessionKey(sessionID)+":access_token"),
		)
		if err != nil {
			return "", fmt.Errorf("decrypt access token: %w", err)
		}

		return accessToken, nil
	}

	if sess.RefreshToken == nil {
		return "", ErrRefreshTokenNotFound
	}

	decryptedRrefreshToken, err := secretcrypto.Decrypt(
		*sess.RefreshToken,
		[]byte(s.encryptionKey),
		[]byte(bffSessionKey(sessionID)+":refresh_token"),
	)
	if err != nil {
		return "", fmt.Errorf("decrypt refresh token: %w", err)
	}

	token, err := s.client.RefreshToken(ctx, decryptedRrefreshToken)
	if err != nil {
		return "", ErrAccessTokenExpired
	}

	encryptedAccessToken, err := s.encryptSessionToken(
		sessionID,
		"access_token",
		token.AccessToken,
	)
	if err != nil {
		return "", err
	}
	sess.AccessToken = encryptedAccessToken

	if token.RefreshToken != "" {
		encryptedRefreshToken, err := s.encryptSessionToken(
			sessionID,
			"refresh_token",
			token.RefreshToken,
		)
		if err != nil {
			return "", err
		}

		sess.RefreshToken = &encryptedRefreshToken
	}

	sess.TokenExpiresAt = token.Expiry
	sess.TokenType = token.TokenType

	if err := s.repo.Update(ctx, sessionID, sess); err != nil {
		return "", fmt.Errorf("update bff session: %w", err)
	}

	return token.AccessToken, nil
}

func (s *Service) revokeSessionToken(
	ctx context.Context,
	sessionID string,
	token secretcrypto.EncryptedValue,
	tokenType string,
) error {
	decrypted, err := secretcrypto.Decrypt(
		token,
		[]byte(s.encryptionKey),
		[]byte(bffSessionKey(sessionID)+":"+tokenType),
	)
	if err != nil {
		return fmt.Errorf("decrypt %s: %w", tokenType, err)
	}

	if err := s.client.RevokeToken(ctx, decrypted, tokenType); err != nil {
		return fmt.Errorf("revoke %s: %w", tokenType, err)
	}

	return nil
}

func (s *Service) encryptSessionToken(
	sessionID,
	tokenType,
	rawToken string) (secretcrypto.EncryptedValue, error) {
	aad := []byte(bffSessionKey(sessionID) + ":" + tokenType)

	encrypted, err := secretcrypto.Encrypt(
		rawToken,
		[]byte(s.encryptionKey),
		s.keyID,
		aad,
	)
	if err != nil {
		return secretcrypto.EncryptedValue{}, fmt.Errorf("encrypt %s: %w", tokenType, err)
	}
	return encrypted, nil
}
