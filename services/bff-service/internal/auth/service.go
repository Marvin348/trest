package auth

import (
	"context"
	"fmt"

	"github.com/Marvin348/bff-service/internal/oauthflow"
	"github.com/Marvin348/bff-service/internal/session"
	"github.com/Marvin348/trest/packages/platform/apperror"
)

type Service struct {
	sessionService *session.Service
	oauthService   *oauthflow.Service
	client         *Client
}

func NewService(sessionService *session.Service,
	oauthService *oauthflow.Service, client *Client) *Service {
	return &Service{
		sessionService: sessionService,
		oauthService:   oauthService,
		client:         client,
	}
}

func (s *Service) LoginWithTrest(ctx context.Context, state, code,
	browserBinding string) (*session.CreateResult, error) {
	flow, err := s.oauthService.Consume(ctx, state, browserBinding)
	if err != nil {
		return nil, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Invalid or expired OAuth state",
		}
	}

	token, err := s.client.ExchangeCode(ctx, code, flow.CodeVerifier)
	if err != nil {
		return nil, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "OAuth code exchange failed",
		}
	}

	sess, err := s.sessionService.Create(ctx, token)
	if err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	return sess, nil
}
