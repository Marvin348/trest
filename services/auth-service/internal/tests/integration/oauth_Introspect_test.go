package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Marvin348/auth-service/internal/app"
	"github.com/Marvin348/auth-service/internal/authorization"
	"github.com/Marvin348/auth-service/internal/tests/testutil"
	"github.com/Marvin348/auth-service/internal/transport"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestIntrospectActiveAccessToken(t *testing.T) {
	router, redisClient := newIntrospectionTestRouter(t)
	clientID, clientSecret := registerClientCredentials(t, router, introspectionClientBody())
	client, flow, sessionCookie := prepareConsent(t, router, redisClient)
	code := approveConsent(t, router, flow, sessionCookie)
	tokens := exchangeAuthorizationCode(t, router, client, code, flow.CodeVerifier)

	rec := introspectToken(router, clientID, clientSecret, tokens.AccessToken)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var response struct {
		Active   bool   `json:"active"`
		ClientID string `json:"client_id"`
		Scope    string `json:"scope"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.True(t, response.Active)
	require.Equal(t, client.ID, response.ClientID)
	require.ElementsMatch(t, client.Scopes, strings.Fields(response.Scope))
}

func TestIntrospectUnknownToken(t *testing.T) {
	router, _ := newIntrospectionTestRouter(t)
	clientID, clientSecret := registerClientCredentials(t, router, introspectionClientBody())

	rec := introspectToken(router, clientID, clientSecret, "unknown-token")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"active":false}`, rec.Body.String())
}

func TestIntrospectRejectsRefreshToken(t *testing.T) {
	router, redisClient := newIntrospectionTestRouter(t)
	clientID, clientSecret := registerClientCredentials(t, router, introspectionClientBody())
	client, flow, sessionCookie := prepareConsent(t, router, redisClient)
	code := approveConsent(t, router, flow, sessionCookie)
	tokens := exchangeAuthorizationCode(t, router, client, code, flow.CodeVerifier)
	require.NotEmpty(t, tokens.RefreshToken)

	rec := introspectToken(router, clientID, clientSecret, tokens.RefreshToken)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"active":false}`, rec.Body.String())
}

func TestIntrospectRejectsInvalidClientCredentials(t *testing.T) {
	router, redisClient := newIntrospectionTestRouter(t)
	clientID, _ := registerClientCredentials(t, router, introspectionClientBody())
	oauthClientID, oauthClientSecret := registerClientCredentials(t, router, registerClientBody(false, []string{"projects:read"}))
	client, flow, sessionCookie := prepareConsent(t, router, redisClient)
	code := approveConsent(t, router, flow, sessionCookie)
	tokens := exchangeAuthorizationCode(t, router, client, code, flow.CodeVerifier)

	for _, tc := range []struct {
		name         string
		clientID     string
		clientSecret string
	}{
		{"wrong secret", clientID, "wrong-secret"},
		{"missing credentials", "", ""},
		{"oauth client", oauthClientID, oauthClientSecret},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := introspectToken(router, tc.clientID, tc.clientSecret, tokens.AccessToken)
			require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())

			var response struct {
				Error string `json:"error"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
			require.Equal(t, "request_unauthorized", response.Error)
		})
	}
}

func newIntrospectionTestRouter(t *testing.T) (http.Handler, *redis.Client) {
	t.Helper()

	testutil.ResetDB(t, testDB)
	redisClient := testutil.StartRedis(t)
	mux := http.NewServeMux()
	app.RegisterRoutes(mux, testDB, redisClient, false, []byte(testOAuthGlobalSecret), testClientAdminToken)
	return transport.CSRF(mux), redisClient
}

func registerClientCredentials(t *testing.T, router http.Handler, body map[string]any) (clientID, clientSecret string) {
	t.Helper()

	rec := registerClient(t, router, testClientAdminToken, body)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var response authorization.RegisterClientResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.NotEmpty(t, response.ClientID)
	require.NotNil(t, response.ClientSecret)
	return response.ClientID, *response.ClientSecret
}

func introspectToken(router http.Handler, clientID, clientSecret, token string) *httptest.ResponseRecorder {
	form := url.Values{"token": {token}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/introspect", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if clientID != "" || clientSecret != "" {
		req.SetBasicAuth(clientID, clientSecret)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}
