package user

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/Marvin348/auth-service/internal/oauthflow"
	"github.com/Marvin348/auth-service/internal/provider"
	"github.com/Marvin348/auth-service/internal/security"
	"github.com/Marvin348/auth-service/internal/session"
	"github.com/Marvin348/trest/packages/platform/apperror"
)

type Service struct {
	repo           *Repository
	sessionService *session.Service
	oauthService   *oauthflow.Service
	githubProvider *provider.GitHubProvider
}

func NewService(repo *Repository, sessionService *session.Service,
	oauthService *oauthflow.Service,
	githubProvider *provider.GitHubProvider) *Service {
	return &Service{
		repo:           repo,
		sessionService: sessionService,
		oauthService:   oauthService,
		githubProvider: githubProvider,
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
		if errors.Is(err, ErrUserNotFound) {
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

func (s *Service) LoginWithGitHub(ctx context.Context,
	code, state, browserBinding string) (*LoginResult, error) {
	flow, err := s.oauthService.Consume(ctx, state, browserBinding)
	if err != nil {
		return nil, err
	}

	token, err := s.githubProvider.ExchangeCode(ctx, code, flow.CodeVerifier)
	if err != nil {
		return nil, err
	}

	ghUser, err := s.githubProvider.GetUser(ctx, token)
	if err != nil {
		return nil, err
	}
	providerUserID := strconv.FormatInt(ghUser.ID, 10)

	user, err := s.repo.FindByIdentity(ctx, "github", providerUserID)

	if errors.Is(err, ErrUserNotFound) {
		email, err := s.githubProvider.GetVerifiedEmail(ctx, token)
		if err != nil {
			if errors.Is(err, provider.ErrNoVerifiedEmail) {
				return nil, &apperror.AppError{
					Code:    apperror.Validation,
					Message: "A verified GitHub email is required",
					Cause:   err,
				}
			}

			return nil, fmt.Errorf("get verified github email: %w", err)
		}

		user, err = s.repo.CreateWithIdentity(ctx, email, "github", providerUserID)
		if err != nil {
			if errors.Is(err, ErrUserNotFound) {
				return nil, &apperror.AppError{
					Code:    apperror.Conflict,
					Message: "Email already exists",
					Cause:   err,
				}
			}
			return nil, fmt.Errorf("create user with identity: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("find user by identity: %w", err)
	}

	session, err := s.sessionService.Create(ctx, user.ID)
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	return &LoginResult{
		UserID:                 user.ID,
		SessionID:              session.ID,
		ExpiresAt:              session.ExpiresAt,
		PendingAuthorizationID: flow.PendingAuthorizationID,
	}, nil

}
