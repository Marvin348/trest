package user

import (
	"context"
	"errors"
	"fmt"

	"github.com/Marvin348/internal/security"
	"github.com/Marvin348/internal/session"
	"github.com/Marvin348/trest/packages/platform/apperror"
)

type Service struct {
	repo           *Repository
	sessionService *session.Service
}

func NewService(repo *Repository, sessionService *session.Service) *Service {
	return &Service{
		repo:           repo,
		sessionService: sessionService,
	}
}

func (s *Service) RegisterWithPassword(ctx context.Context,
	params RegisterParams) (*User, error) {

	passwordHash, err := security.HashPassword(params.Password)
	if err != nil {
		return nil, &apperror.AppError{
			Code:    apperror.Internal,
			Message: "Failed to register user",
			Cause:   fmt.Errorf("hash password: %w", err),
		}
	}

	user, err := s.repo.CreateWithPassword(ctx, params.Email, passwordHash)
	if err != nil {
		if errors.Is(err, ErrDuplicateEmail) {
			return nil, &apperror.AppError{
				Code:    apperror.Conflict,
				Message: "Email already exists",
				Cause:   err,
			}
		}

		return nil, fmt.Errorf("register user with password: %w", err)
	}

	return user, nil
}

func (s *Service) LoginWithPassword(ctx context.Context,
	params LoginParams) (*LoginResult, error) {
	loginCredentials, err := s.repo.FindByEmail(ctx, params.Email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			_, _ = security.VerifyPassword(
				params.Password,
				security.DummyArgon2Hash,
			)

			return nil, &apperror.AppError{
				Code:    apperror.Unauthorized,
				Message: "Invalid email or password",
				Cause:   err,
			}
		}

		return nil, fmt.Errorf("find user credentials: %w", err)
	}

	validPassword, err := security.VerifyPassword(
		params.Password,
		loginCredentials.PasswordHash,
	)
	if err != nil {
		return nil, fmt.Errorf("verify password: %w", err)
	}

	if !validPassword {
		return nil, &apperror.AppError{
			Code:    apperror.Unauthorized,
			Message: "Invalid email or password",
		}
	}

	session, err := s.sessionService.Create(ctx, loginCredentials.UserID)
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	return &LoginResult{
		UserID:    loginCredentials.UserID,
		SessionID: session.ID,
		ExpiresAt: session.ExpiresAt,
	}, nil
}
