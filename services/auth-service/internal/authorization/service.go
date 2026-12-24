package authorization

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"

	"github.com/Marvin348/auth-service/internal/security"
	"github.com/Marvin348/auth-service/internal/session"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/ory/fosite"
)

type Service struct {
	sessionService *session.Service
	oauth          fosite.OAuth2Provider
	hasher         fosite.Hasher
	pendingRepo    *PendingRepository
	repo           *Repository
}

func NewService(oauth fosite.OAuth2Provider,
	sessionService *session.Service,
	pendingRepo *PendingRepository,
	repo *Repository, hasher fosite.Hasher,
) *Service {
	return &Service{
		oauth:          oauth,
		hasher:         hasher,
		sessionService: sessionService,
		pendingRepo:    pendingRepo,
		repo:           repo,
	}
}

var allowedScopes = map[string]struct{}{
	"projects:read":      {},
	"projects:write":     {},
	"applications:read":  {},
	"applications:write": {},
	"deployments:read":   {},
	"deployments:write":  {},
	"offline_access":     {},
}

func (s *Service) RegisterClient(ctx context.Context,
	input RegisterClientInput) (*RegisterClientResponse, error) {
	if input.IsPublic == nil {
		return nil, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "is_public is required",
		}
	}

	var params CreateClientParams

	switch input.ClientType {
	case ClientTypeOAuth:
		if len(input.Scopes) == 0 {
			return nil, &apperror.AppError{
				Code:    apperror.Validation,
				Message: "OAuth clients require at least one scope",
			}
		}
		if len(input.RedirectURIs) == 0 {
			return nil, &apperror.AppError{
				Code:    apperror.Validation,
				Message: "OAuth clients require at least one redirect URI",
			}
		}
		for _, scope := range input.Scopes {
			if _, allowed := allowedScopes[scope]; !allowed {
				return nil, &apperror.AppError{
					Code:    apperror.Validation,
					Message: "Unsupported scope: " + scope,
				}
			}
		}

		params = CreateClientParams{
			Name:          input.Name,
			IsPublic:      *input.IsPublic,
			RedirectURIs:  input.RedirectURIs,
			Scopes:        input.Scopes,
			GrantTypes:    []string{"authorization_code", "refresh_token"},
			ResponseTypes: []string{"code"},
			ClientType:    "oauth",
		}

	case ClientTypeIntrospection:
		if *input.IsPublic {
			return nil, &apperror.AppError{
				Code:    apperror.Validation,
				Message: "Introspection clients must be confidential",
			}
		}
		if len(input.Scopes) > 0 || len(input.RedirectURIs) > 0 {
			return nil, &apperror.AppError{
				Code:    apperror.Validation,
				Message: "Introspection clients cannot have scopes or redirect URIs",
			}
		}

		params = CreateClientParams{
			Name:          input.Name,
			IsPublic:      false,
			RedirectURIs:  []string{},
			Scopes:        []string{},
			GrantTypes:    []string{},
			ResponseTypes: []string{},
			ClientType:    "introspection",
		}

	default:
		return nil, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Unsupported client type",
		}
	}

	var clientSecret *string

	if !params.IsPublic {
		secret, err := generateClientSecret()
		if err != nil {
			return nil, err
		}

		hash, err := s.hasher.Hash(ctx, []byte(secret))
		if err != nil {
			return nil, fmt.Errorf("hash client secret: %w", err)
		}

		secretHash := string(hash)
		params.SecretHash = &secretHash
		clientSecret = &secret
	}

	client, err := s.repo.Save(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("save oath client: %w", err)
	}

	return &RegisterClientResponse{
		ClientID:      client.ID,
		ClientSecret:  clientSecret,
		Name:          client.Name,
		IsPublic:      client.IsPublic,
		RedirectURIs:  client.RedirectURIs,
		Scopes:        client.Scopes,
		GrantTypes:    client.GrantTypes,
		ResponseTypes: client.ResponseTypes,
		CreatedAt:     client.CreatedAt,
		ClientType:    client.ClientType,
	}, nil
}

func (s *Service) Authorize(ctx context.Context,
	sessionID string, query string) (*PendingAuthorizationResult, error) {
	if sessionID == "" {
		return s.createPendingAuthorization(ctx, query, PurposeLogin, "")
	}

	sess, err := s.sessionService.GetByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, session.ErrSessionNotFound) ||
			errors.Is(err, session.ErrSessionExpired) {
			return s.createPendingAuthorization(ctx, query, PurposeLogin, "")
		}

		return nil, fmt.Errorf("authorize: %w", err)
	}

	return s.createPendingAuthorization(ctx, query, PurposeConsent, sess.UserID.String())
}

func (s *Service) createPendingAuthorization(
	ctx context.Context,
	query string,
	purpose string,
	userID string,
) (*PendingAuthorizationResult, error) {
	flowID, err := security.GenerateRandomToken()

	if err != nil {
		return nil, fmt.Errorf("generate flow id: %w", err)
	}

	browserBinding, err := security.GenerateRandomToken()
	if err != nil {
		return nil, fmt.Errorf("generate browser binding: %w", err)
	}

	pending := PendingAuthorization{
		Query:          query,
		BrowserBinding: browserBinding,
		Purpose:        purpose,
		UserID:         userID,
	}

	err = s.pendingRepo.Save(ctx, flowID, pending, pendingAuthorizationTTL)
	if err != nil {
		return nil, fmt.Errorf("save pending authorization: %w", err)
	}

	return &PendingAuthorizationResult{
		FlowID:         flowID,
		BrowserBinding: browserBinding,
		Purpose:        purpose,
	}, nil
}

func (s *Service) Resume(ctx context.Context,
	sessionID string, flowID string, browserBinding string) (string, error) {
	_, err := s.sessionService.GetByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, session.ErrSessionNotFound) ||
			errors.Is(err, session.ErrSessionExpired) {
			return "", ErrLoginRequired
		}

		return "", fmt.Errorf("get session: %w", err)
	}

	pending, err := s.pendingRepo.Consume(ctx, flowID, browserBinding, PurposeLogin, "")
	if err != nil {
		return "", fmt.Errorf("consume pending authorization: %w", err)
	}

	return pending.Query, nil
}

func (s *Service) consumeConsent(
	ctx context.Context,
	sessionID string,
	flowID string,
	browserBinding string,
) (*PendingAuthorization, string, error) {
	sess, err := s.sessionService.GetByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, session.ErrSessionNotFound) ||
			errors.Is(err, session.ErrSessionExpired) {
			return nil, "", ErrLoginRequired
		}

		return nil, "", fmt.Errorf("get session: %w", err)
	}

	userID := sess.UserID.String()

	pending, err := s.pendingRepo.Consume(
		ctx,
		flowID,
		browserBinding,
		PurposeConsent,
		userID,
	)
	if err != nil {
		return nil, "", fmt.Errorf("consume consent: %w", err)
	}

	return pending, userID, nil
}

func (s *Service) Consent(
	ctx context.Context,
	sessionID string,
	flowID string,
	browserBinding string,
	approved bool,
) (fosite.AuthorizeRequester, fosite.AuthorizeResponder, error) {
	pending, userID, err := s.consumeConsent(ctx, sessionID, flowID, browserBinding)
	if err != nil {
		return nil, nil, err
	}

	ar, err := s.restoreAuthorizationRequest(ctx, pending.Query)
	if err != nil {
		return ar, nil, err
	}

	if !approved {
		return ar, nil, fosite.ErrAccessDenied
	}

	// Grant the requested scopes after explicit user consent.
	for _, scope := range ar.GetRequestedScopes() {
		ar.GrantScope(scope)
	}

	oauthSession := &fosite.DefaultSession{
		Subject: userID,
	}

	// Generate the authorization code and persist
	// the authorization code and PKCE session in Redis.
	res, err := s.oauth.NewAuthorizeResponse(
		ctx,
		ar,
		oauthSession,
	)
	return ar, res, err
}

func (s *Service) GetConsent(
	ctx context.Context,
	sessionID string,
	flowID string,
	browserBinding string,
) (*ConsentDetails, error) {
	sess, err := s.sessionService.GetByID(ctx, sessionID)
	if err != nil {
		if errors.Is(err, session.ErrSessionNotFound) ||
			errors.Is(err, session.ErrSessionExpired) {
			return nil, ErrLoginRequired
		}

		return nil, fmt.Errorf("get session: %w", err)
	}

	pending, err := s.pendingRepo.Get(ctx, flowID)
	if err != nil {
		return nil, fmt.Errorf("get pending authorization: %w", err)
	}

	if pending.Purpose != PurposeConsent ||
		pending.UserID != sess.UserID.String() ||
		subtle.ConstantTimeCompare(
			[]byte(pending.BrowserBinding),
			[]byte(browserBinding),
		) != 1 {
		return nil, ErrInvalidPendingAuthorization
	}

	ar, err := s.restoreAuthorizationRequest(ctx, pending.Query)
	if err != nil {
		return nil, err
	}

	client, err := s.repo.GetByID(
		ctx,
		ar.GetClient().GetID(),
	)
	if err != nil {
		return nil, fmt.Errorf("get oauth client: %w", err)
	}

	return &ConsentDetails{
		ClientID:   client.ID,
		ClientName: client.Name,
		Scopes:     ar.GetRequestedScopes(),
	}, nil
}
