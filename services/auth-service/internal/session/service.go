package session

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"time"
	"uuid"

	"github.com/Marvin348/trest/packages/platform/apperror"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{
		repo: repo,
	}
}

const sessionTTL = 7 * 24 * time.Hour

func (s *Service) Create(ctx context.Context,
	userID uuid.UUID) (*CreatedSession, error) {
	sessionID, err := generateSessionID()
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	sess := Session{
		UserID:    userID,
		CreatedAt: now,
		ExpiresAt: now.Add(sessionTTL),
	}

	err = s.repo.Save(ctx, sessionID, sess, sessionTTL)
	if err != nil {
		return nil, err
	}

	return &CreatedSession{
		ID:        sessionID,
		ExpiresAt: sess.ExpiresAt,
	}, nil
}

func (s *Service) Delete(ctx context.Context, sessionID string) error {
	if err := s.repo.Delete(ctx, sessionID); err != nil {
		return apperror.FromError(err, "Failed to log out")
	}
	return nil
}

func (s *Service) GetByID(ctx context.Context,
	sessionID string) (*Session, error) {
	session, err := s.repo.GetByID(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("get session: %w", err)
	}

	if !time.Now().Before(session.ExpiresAt) {
        return nil, ErrSessionExpired
    }

	return session, nil
}

func generateSessionID() (string, error) {
	b := make([]byte, 32)

	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate session ID: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(b), nil
}
