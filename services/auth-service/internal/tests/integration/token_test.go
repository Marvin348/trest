package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Marvin348/auth-service/internal/authorization"
	"github.com/ory/fosite"
	"github.com/ory/fosite/compose"
	"github.com/stretchr/testify/require"
)

func TestGenerateToken(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client, flow, sessionCookie := prepareConsent(t, router, redisClient)
	code := approveConsent(t, router, flow, sessionCookie)

	tokens := exchangeAuthorizationCode(t, router, client, code, flow.CodeVerifier)
	assertIssuedTokens(t, tokens, client.Scopes)

	replay := requestToken(t, router, authorizationCodeForm(client, code, flow.CodeVerifier))
	assertInvalidTokenGrant(t, replay)
}

func TestTokenRejectsInvalidCodeExchange(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client, flow, sessionCookie := prepareConsent(t, router, redisClient)
	otherClient := createOAuthClient(t)
	code := approveConsent(t, router, flow, sessionCookie)

	for _, tc := range []struct{ name, field, value string }{
		{"unknown code", "code", "unknown-code"},
		{"missing verifier", "code_verifier", ""},
		{"wrong verifier", "code_verifier", strings.Repeat("x", 43)},
		{"other client", "client_id", otherClient.ID},
		{"wrong redirect URI", "redirect_uri", "https://client.example/other-callback"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := authorizationCodeForm(client, code, flow.CodeVerifier)
			form.Set(tc.field, tc.value)
			assertInvalidTokenGrant(t, requestToken(t, router, form))
		})
	}

	for _, pattern := range []string{"oauth:access:*", "oauth:refresh:*"} {
		keys, err := redisClient.Keys(t.Context(), pattern).Result()
		require.NoError(t, err)
		require.Empty(t, keys, "failed exchanges must not store tokens")
	}
	tokens := exchangeAuthorizationCode(t, router, client, code, flow.CodeVerifier)
	assertIssuedTokens(t, tokens, client.Scopes)
}

func TestTokenRefreshRotatesAndRevokesOnReuse(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client, flow, sessionCookie := prepareConsent(t, router, redisClient)
	code := approveConsent(t, router, flow, sessionCookie)
	issued := exchangeAuthorizationCode(t, router, client, code, flow.CodeVerifier)
	form := url.Values{
		"grant_type": {"refresh_token"}, "client_id": {client.ID}, "refresh_token": {issued.RefreshToken},
	}

	rec := requestToken(t, router, form)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var rotated tokenResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &rotated))
	assertIssuedTokens(t, rotated, client.Scopes)
	require.NotEqual(t, issued.AccessToken, rotated.AccessToken)
	require.NotEqual(t, issued.RefreshToken, rotated.RefreshToken)

	strategy := compose.NewOAuth2HMACStrategy(&fosite.Config{GlobalSecret: []byte(testOAuthGlobalSecret)})
	store := authorization.NewStorage(nil, redisClient)
	oldAccess := strategy.AccessTokenSignature(t.Context(), issued.AccessToken)
	newAccess := strategy.AccessTokenSignature(t.Context(), rotated.AccessToken)
	_, err := store.GetAccessTokenSession(t.Context(), oldAccess, &fosite.DefaultSession{})
	require.ErrorIs(t, err, fosite.ErrNotFound)
	_, err = store.GetAccessTokenSession(t.Context(), newAccess, &fosite.DefaultSession{})
	require.NoError(t, err)

	assertInvalidTokenGrant(t, requestToken(t, router, form))
	_, err = store.GetAccessTokenSession(t.Context(), newAccess, &fosite.DefaultSession{})
	require.ErrorIs(t, err, fosite.ErrNotFound, "reusing the old refresh token must revoke the new access token")
	form.Set("refresh_token", rotated.RefreshToken)
	assertInvalidTokenGrant(t, requestToken(t, router, form))
}

func TestTokenRejectsInvalidRefresh(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client, flow, sessionCookie := prepareConsent(t, router, redisClient)
	otherClient := createOAuthClient(t)
	code := approveConsent(t, router, flow, sessionCookie)
	issued := exchangeAuthorizationCode(t, router, client, code, flow.CodeVerifier)

	for _, tc := range []struct{ name, clientID, refreshToken string }{
		{"missing token", client.ID, ""},
		{"unknown token", client.ID, "unknown-refresh-token"},
		{"other client", otherClient.ID, issued.RefreshToken},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := url.Values{
				"grant_type": {"refresh_token"}, "client_id": {tc.clientID}, "refresh_token": {tc.refreshToken},
			}
			assertInvalidTokenGrant(t, requestToken(t, router, form))
		})
	}

	rec := requestToken(t, router, url.Values{
		"grant_type": {"refresh_token"}, "client_id": {client.ID}, "refresh_token": {issued.RefreshToken},
	})
	require.Equal(t, http.StatusOK, rec.Code, "failed refresh requests must leave the token usable: %s", rec.Body.String())
}

func authorizationCodeForm(client *authorization.Client, code, verifier string) url.Values {
	return url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {client.ID},
		"redirect_uri":  {client.RedirectURIs[0]},
		"code":          {code},
		"code_verifier": {verifier},
	}
}

func requestToken(t *testing.T, router http.Handler, form url.Values) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func assertIssuedTokens(t *testing.T, tokens tokenResponse, scopes []string) {
	t.Helper()

	require.NotEmpty(t, tokens.AccessToken)
	require.NotEmpty(t, tokens.RefreshToken)
	require.Equal(t, "bearer", tokens.TokenType)
	require.Positive(t, tokens.ExpiresIn)
	require.ElementsMatch(t, scopes, strings.Fields(tokens.Scope))
}

func assertInvalidTokenGrant(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	var response struct {
		tokenResponse
		Error string `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, "invalid_grant", response.Error)
	require.Empty(t, response.AccessToken)
	require.Empty(t, response.RefreshToken)
}
