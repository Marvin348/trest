package oauthflow

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"time"

	"github.com/Marvin348/auth-service/internal/security"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"golang.org/x/oauth2"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{
		repo: repo,
	}
}

const flowTTL = 10 * time.Minute

func (s *Service) Create(ctx context.Context, flowID string) (*CreatedFlow, error) {
	state, err := security.GenerateRandomToken()
	if err != nil {
		return nil, fmt.Errorf("generate state: %w", err)
	}

	browserBindings, err := security.GenerateRandomToken()
	if err != nil {
		return nil, fmt.Errorf("generate browser binding: %w", err)
	}

	codeVerifier := oauth2.GenerateVerifier()

	flow := OAuthFlow{
		CodeVerifier:           codeVerifier,
		BrowserBinding:         browserBindings,
		PendingAuthorizationID: flowID,
	}

	if err := s.repo.Save(ctx, state, flow, flowTTL); err != nil {
		return nil, err
	}

	return &CreatedFlow{
		State:          state,
		BrowserBinding: browserBindings,
		CodeVerifier:   codeVerifier,
	}, nil
}

func (s *Service) Consume(ctx context.Context,
	state string,
	browserBinding string,
) (*OAuthFlow, error) {
	flow, err := s.repo.Get(ctx, state)
	if err != nil {
		if errors.Is(err, ErrFlowNotFound) {
			return nil, &apperror.AppError{
				Code:    apperror.Validation,
				Message: "Invalid or expired OAuth flow",
			}
		}

		return nil, fmt.Errorf("consume oauth flow: %w", err)
	}

	if subtle.ConstantTimeCompare(
		[]byte(flow.BrowserBinding),
		[]byte(browserBinding),
	) != 1 {
		return nil, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Invalid or expired OAuth flow",
		}
	}

	return flow, nil
}
