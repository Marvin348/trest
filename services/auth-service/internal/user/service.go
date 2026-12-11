package user

import (
	"context"
	"errors"
	"fmt"

	"github.com/Marvin348/internal/security"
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
