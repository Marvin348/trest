package authorization

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Marvin348/auth-service/internal/tests/testutil"
	"github.com/ory/fosite"
	"github.com/ory/fosite/compose"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

func TestTokenTransactionRollback(t *testing.T) {
	client := testutil.StartRedis(t)
	store := NewStorage(nil, client)
	ctx := context.Background()

	request := tokenTestRequest()
	require.NoError(t, store.CreateAuthorizeCodeSession(ctx, "code", request))
	require.NoError(t, store.CreatePKCERequestSession(ctx, "code", request))

	tx, err := store.BeginTX(ctx)
	require.NoError(t, err)
	require.NoError(t, store.InvalidateAuthorizeCodeSession(tx, "code"))
	require.NoError(t, store.CreateAccessTokenSession(tx, "access", request))
	require.NoError(t, store.CreateRefreshTokenSession(tx, "refresh", "access", request))

	// Even before rollback, none of the staged changes are visible.
	_, err = store.GetAuthorizeCodeSession(ctx, "code", &fosite.DefaultSession{})
	require.NoError(t, err)
	require.NoError(t, store.Rollback(tx))
	_, err = store.GetPKCERequestSession(ctx, "code", &fosite.DefaultSession{})
	require.NoError(t, err)
	assertMissingTokenKeys(t, client, accessAuthorizeKey("access"), refreshAuthorizeKey("refresh"))
}

func TestTokenTransactionRejectsInvalidIndexBeforeWriting(t *testing.T) {
	client := testutil.StartRedis(t)
	store := NewStorage(nil, client)
	ctx := context.Background()

	request := tokenTestRequest()
	require.NoError(t, store.CreateAuthorizeCodeSession(ctx, "code", request))
	require.NoError(t, store.CreatePKCERequestSession(ctx, "code", request))
	// A corrupt index would make SADD fail. The commit must catch it first.
	require.NoError(t, client.Set(ctx, refreshAuthorizeRequestKey(request.GetID()), "not-a-set", time.Minute).Err())

	tx, err := store.BeginTX(ctx)
	require.NoError(t, err)
	require.NoError(t, store.InvalidateAuthorizeCodeSession(tx, "code"))
	require.NoError(t, store.CreateAccessTokenSession(tx, "access", request))
	require.NoError(t, store.CreateRefreshTokenSession(tx, "refresh", "access", request))
	require.ErrorContains(t, store.Commit(tx), "invalid token index type")
	require.NoError(t, store.Rollback(tx))

	_, err = store.GetAuthorizeCodeSession(ctx, "code", &fosite.DefaultSession{})
	require.NoError(t, err)

	_, err = store.GetPKCERequestSession(ctx, "code", &fosite.DefaultSession{})
	require.NoError(t, err)
	assertMissingTokenKeys(t, client, accessAuthorizeKey("access"), refreshAuthorizeKey("refresh"))
}

func TestTokenRotationRejectsDeniedCommandBeforeWriting(t *testing.T) {
	client := testutil.StartRedis(t)
	store := NewStorage(nil, client)
	ctx := context.Background()

	request := tokenTestRequest()
	require.NoError(t, store.CreateAccessTokenSession(ctx, "old-access", request))
	require.NoError(t, store.CreateRefreshTokenSession(ctx, "old-refresh", "old-access", request))

	tx, err := store.BeginTX(ctx)
	require.NoError(t, err)
	require.NoError(t, store.RotateRefreshToken(tx, request.GetID(), "old-refresh"))
	require.NoError(t, store.CreateAccessTokenSession(tx, "new-access", request))
	require.NoError(t, store.CreateRefreshTokenSession(tx, "new-refresh", "new-access", request))
	require.NoError(t, client.Do(ctx, "ACL", "SETUSER", "default", "-sadd").Err())
	t.Cleanup(func() {
		require.NoError(t, client.Do(context.Background(), "ACL", "SETUSER", "default", "+sadd").Err())
	})

	require.ErrorContains(t, store.Commit(tx), "command not permitted")
	_, err = store.GetRefreshTokenSession(ctx, "old-refresh", &fosite.DefaultSession{})
	require.NoError(t, err)

	_, err = store.GetAccessTokenSession(ctx, "old-access", &fosite.DefaultSession{})
	require.NoError(t, err)
	assertMissingTokenKeys(t, client, accessAuthorizeKey("new-access"), refreshAuthorizeKey("new-refresh"))
}

func TestTokenRotationAllowsOnlyOneConcurrentCommit(t *testing.T) {
	client := testutil.StartRedis(t)
	store := NewStorage(nil, client)
	ctx := context.Background()

	request := tokenTestRequest()
	require.NoError(t, store.CreateAccessTokenSession(ctx, "old-access", request))
	require.NoError(t, store.CreateRefreshTokenSession(ctx, "old-refresh", "old-access", request))

	transactions := make([]context.Context, 2)
	for i, suffix := range []string{"first", "second"} {
		tx, err := store.BeginTX(ctx)
		require.NoError(t, err)
		require.NoError(t, store.RotateRefreshToken(tx, request.GetID(), "old-refresh"))
		require.NoError(t, store.CreateAccessTokenSession(tx, suffix+"-access", request))
		require.NoError(t, store.CreateRefreshTokenSession(tx, suffix+"-refresh", suffix+"-access", request))
		transactions[i] = tx
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	for _, tx := range transactions {
		go func() {
			<-start
			results <- store.Commit(tx)
		}()
	}
	close(start)

	first, second := <-results, <-results
	if first == nil {
		require.ErrorIs(t, second, fosite.ErrSerializationFailure)
	} else {
		require.ErrorIs(t, first, fosite.ErrSerializationFailure)
		require.NoError(t, second)
	}
	_, err := store.GetRefreshTokenSession(ctx, "old-refresh", &fosite.DefaultSession{})
	require.ErrorIs(t, err, fosite.ErrInactiveToken)

	assertMissingTokenKeys(t, client, accessAuthorizeKey("old-access"))
	accessTokens, err := client.Keys(ctx, "oauth:access:*").Result()

	require.NoError(t, err)
	require.Len(t, accessTokens, 1)
	refreshTokens, err := client.Keys(ctx, "oauth:refresh:*").Result()
	require.NoError(t, err)
	require.Len(t, refreshTokens, 2, "old inactive token and exactly one new token")
}

func TestTokenFamilyRevocationUsesOneTransaction(t *testing.T) {
	client := testutil.StartRedis(t)
	store := NewStorage(nil, client)
	ctx := context.Background()

	request := tokenTestRequest()
	for _, suffix := range []string{"first", "second"} {
		require.NoError(t, store.CreateAccessTokenSession(ctx, suffix+"-access", request))
		require.NoError(t, store.CreateRefreshTokenSession(ctx, suffix+"-refresh", suffix+"-access", request))
	}

	tx, err := store.BeginTX(ctx)
	require.NoError(t, err)
	require.NoError(t, store.DeleteRefreshTokenSession(tx, "first-refresh"))
	require.NoError(t, store.RevokeRefreshToken(tx, request.GetID()))
	require.NoError(t, store.RevokeAccessToken(tx, request.GetID()))
	_, err = store.GetRefreshTokenSession(ctx, "second-refresh", &fosite.DefaultSession{})
	require.NoError(t, err, "revocation must not take effect before commit")
	require.NoError(t, store.Commit(tx))

	assertMissingTokenKeys(t, client, refreshAuthorizeKey("first-refresh"),
		accessAuthorizeKey("first-access"), accessAuthorizeKey("second-access"))
	_, err = store.GetRefreshTokenSession(ctx, "second-refresh", &fosite.DefaultSession{})
	require.ErrorIs(t, err, fosite.ErrInactiveToken)
}

func TestFositeTokenExchangeCanRetryAfterCommitFailure(t *testing.T) {
	client := testutil.StartRedis(t)
	store := NewStorage(nil, client)
	ctx := context.Background()

	oauthClient := &fosite.DefaultClient{
		ID: "test-client", Public: true,
		RedirectURIs:  []string{"https://client.example/callback"},
		GrantTypes:    []string{"authorization_code", "refresh_token"},
		ResponseTypes: []string{"code"}, Scopes: []string{"offline_access"},
	}
	config := &fosite.Config{
		GlobalSecret: []byte(strings.Repeat("s", 32)), EnforcePKCE: true,
		RefreshTokenScopes: []string{"offline_access"},
	}
	provider := compose.Compose(config, tokenTestClientStorage{store, oauthClient},
		compose.NewOAuth2HMACStrategy(config), compose.OAuth2AuthorizeExplicitFactory,
		compose.OAuth2RefreshTokenGrantFactory, compose.OAuth2PKCEFactory)
	verifier := oauth2.GenerateVerifier()

	query := url.Values{
		"client_id": {oauthClient.ID}, "redirect_uri": {oauthClient.RedirectURIs[0]},
		"response_type": {"code"}, "scope": {"offline_access"}, "state": {"test-state"},
		"code_challenge": {oauth2.S256ChallengeFromVerifier(verifier)}, "code_challenge_method": {"S256"},
	}
	ar, err := provider.NewAuthorizeRequest(ctx, httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+query.Encode(), nil))

	require.NoError(t, err)
	ar.GrantScope("offline_access")
	authorized, err := provider.NewAuthorizeResponse(ctx, ar, &fosite.DefaultSession{Subject: "test-user"})
	require.NoError(t, err)
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {authorized.GetCode()},
		"client_id": {oauthClient.ID}, "redirect_uri": {oauthClient.RedirectURIs[0]}, "code_verifier": {verifier},
	}

	// Fail the refresh-token index write after validation, then retry the code.
	indexKey := refreshAuthorizeRequestKey(ar.GetID())
	require.NoError(t, client.Set(ctx, indexKey, "not-a-set", time.Minute).Err())

	_, err = exchangeTestToken(ctx, provider, form)
	require.Error(t, err)

	accessTokens, err := client.Keys(ctx, "oauth:access:*").Result()
	require.NoError(t, err)
	require.Empty(t, accessTokens)
	require.NoError(t, client.Del(ctx, indexKey).Err())

	issued, err := exchangeTestToken(ctx, provider, form)
	require.NoError(t, err, "code and PKCE data must survive the failed commit")
	require.NotEmpty(t, issued.GetAccessToken())
	refreshToken, ok := issued.GetExtra("refresh_token").(string)
	require.True(t, ok)
	require.NotEmpty(t, refreshToken)

	refreshed, err := exchangeTestToken(ctx, provider, url.Values{
		"grant_type": {"refresh_token"}, "client_id": {oauthClient.ID}, "refresh_token": {refreshToken},
	})
	require.NoError(t, err)
	require.NotEqual(t, issued.GetAccessToken(), refreshed.GetAccessToken())
	require.NotEqual(t, refreshToken, refreshed.GetExtra("refresh_token"))
	_, err = exchangeTestToken(ctx, provider, form)
	require.Error(t, err, "a successfully consumed authorization code cannot be reused")
}

func tokenTestRequest() *fosite.Request {
	request := fosite.NewRequest()
	request.SetID("test-request")
	request.Session = &fosite.DefaultSession{Subject: "test-user"}
	return request
}

func assertMissingTokenKeys(t *testing.T, client *redis.Client, keys ...string) {
	t.Helper()
	for _, key := range keys {
		exists, err := client.Exists(context.Background(), key).Result()
		require.NoError(t, err)
		require.Zero(t, exists, key)
	}
}

// Only OAuth client lookup is stubbed; Fosite and Redis execute normally.
type tokenTestClientStorage struct {
	*Storage
	client fosite.Client
}

func (s tokenTestClientStorage) GetClient(ctx context.Context, id string) (fosite.Client, error) {
	if id != s.client.GetID() {
		return nil, fosite.ErrNotFound
	}
	return s.client, nil
}

func exchangeTestToken(ctx context.Context, provider fosite.OAuth2Provider,
	form url.Values) (fosite.AccessResponder, error) {
	request := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	ar, err := provider.NewAccessRequest(ctx, request, &fosite.DefaultSession{})
	if err != nil {
		return nil, err
	}
	return provider.NewAccessResponse(ctx, ar)
}
