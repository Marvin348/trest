package authorization

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/ory/fosite"
	"github.com/ory/fosite/compose"
)

const (
	authorizeCodeTTL        = 10 * time.Minute
	accessTokenTTL          = 15 * time.Minute
	refreshTokenTTL         = 7 * 24 * time.Hour
	pendingAuthorizationTTL = 10 * time.Minute
	pkceTTL                 = authorizeCodeTTL
)

func NewOAuthProvider(storage *Storage,
	globalSecret []byte) (fosite.OAuth2Provider, fosite.Hasher) {
	config := &fosite.Config{
		GlobalSecret:                   globalSecret,
		AuthorizeCodeLifespan:          authorizeCodeTTL,
		AccessTokenLifespan:            accessTokenTTL,
		RefreshTokenLifespan:           refreshTokenTTL,
		EnforcePKCE:                    true,
		EnablePKCEPlainChallengeMethod: false,
		RefreshTokenScopes:             []string{"offline_access"},
	}

	strategy := compose.NewOAuth2HMACStrategy(config)

	oauthProvider := compose.Compose(
		config,
		storage,
		strategy,
		compose.OAuth2AuthorizeExplicitFactory,
		compose.OAuth2RefreshTokenGrantFactory,
		compose.OAuth2PKCEFactory,
		compose.OAuth2TokenIntrospectionFactory,
		compose.OAuth2TokenRevocationFactory,
	)

	hasher := config.GetSecretsHasher(context.Background())

	return oauthProvider, hasher
}

func (s *Service) restoreAuthorizationRequest(ctx context.Context,
	query string) (fosite.AuthorizeRequester, error) {
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		"/oauth/authorize?"+query,
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("restore authorization request: %w", err)
	}

	ar, err := s.oauth.NewAuthorizeRequest(ctx, request)
	if err != nil {
		return ar, fmt.Errorf("validate authorization request: %w", err)
	}

	return ar, nil
}
