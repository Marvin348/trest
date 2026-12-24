package integration

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"uuid"

	"github.com/Marvin348/auth-service/internal/authorization"
	"github.com/Marvin348/auth-service/internal/session"
	"github.com/Marvin348/auth-service/internal/transport"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

type authorizationFlow struct {
	ID            string
	RedirectURL   *url.URL
	BindingCookie *http.Cookie
	CodeVerifier  string
	State         string
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
}

// Create a public client using authorization code, refresh tokens and PKCE.
func createOAuthClient(t *testing.T) *authorization.Client {
	t.Helper()

	client := &authorization.Client{
		Name:          "Test OAuth Client",
		RedirectURIs:  []string{"https://client.example/callback"},
		Scopes:        []string{"read", "offline_access"},
		GrantTypes:    []string{"authorization_code", "refresh_token"},
		ResponseTypes: []string{"code"},
		IsPublic:      true,
	}
	err := testDB.QueryRow(context.Background(), `
		INSERT INTO oauth_clients (name, redirect_uris, scopes, grant_types, response_types, is_public)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, created_at
	`, client.Name, client.RedirectURIs, client.Scopes, client.GrantTypes,
		client.ResponseTypes, client.IsPublic).Scan(&client.ID, &client.CreatedAt)
	require.NoError(t, err)
	return client
}

// The user already exists; this only creates a session and its request cookie.
func createAuthenticatedSession(t *testing.T, redisClient *redis.Client, userID uuid.UUID) *http.Cookie {
	t.Helper()

	service := session.NewService(session.NewRepository(redisClient))
	created, err := service.Create(context.Background(), userID)
	require.NoError(t, err)
	return &http.Cookie{Name: transport.SessionCookieName, Value: created.ID}
}

// Make one authorization request. A nil session cookie starts the login path.
func startAuthorization(t *testing.T, router http.Handler,
	client *authorization.Client, sessionCookie *http.Cookie) authorizationFlow {
	t.Helper()

	verifier := oauth2.GenerateVerifier()
	query := authorizationQuery(client, verifier)
	flow := readAuthorizationFlow(t, requestAuthorization(t, router, query, sessionCookie))
	flow.CodeVerifier = verifier
	flow.State = query.Get("state")
	return flow
}

func readAuthorizationFlow(t *testing.T, rec *httptest.ResponseRecorder) authorizationFlow {
	t.Helper()

	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())

	res := rec.Result()
	defer res.Body.Close()

	location, err := res.Location()
	require.NoError(t, err)

	flow := authorizationFlow{RedirectURL: location, ID: location.Query().Get("flow_id")}
	require.NotEmpty(t, flow.ID)

	for _, cookie := range res.Cookies() {
		if cookie.Name == "trest_pending_binding" {
			flow.BindingCookie = cookie
		}
	}
	require.NotNil(t, flow.BindingCookie)
	require.NotEmpty(t, flow.BindingCookie.Value)
	return flow
}

func authorizationQuery(client *authorization.Client, verifier string) url.Values {
	return url.Values{
		"client_id":             {client.ID},
		"redirect_uri":          {client.RedirectURIs[0]},
		"response_type":         {"code"},
		"scope":                 {strings.Join(client.Scopes, " ")},
		"state":                 {"test-oauth-state"},
		"code_challenge":        {oauth2.S256ChallengeFromVerifier(verifier)},
		"code_challenge_method": {"S256"},
	}
}

// Send one request without assuming success, so error tests can use it too.
func requestAuthorization(t *testing.T, router http.Handler,
	query url.Values, sessionCookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+query.Encode(), nil)
	if sessionCookie != nil {
		req.AddCookie(sessionCookie)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func approveConsent(t *testing.T, router http.Handler,
	flow authorizationFlow, sessionCookie *http.Cookie) string {
	t.Helper()

	form := url.Values{"flow_id": {flow.ID}, "decision": {"approve"}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/consent", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.AddCookie(sessionCookie)
	req.AddCookie(flow.BindingCookie)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())

	res := rec.Result()
	defer res.Body.Close()

	location, err := res.Location()
	require.NoError(t, err)
	require.Empty(t, location.Query().Get("error"), location.String())
	require.Equal(t, flow.State, location.Query().Get("state"))

	code := location.Query().Get("code")
	require.NotEmpty(t, code)

	return code
}

func exchangeAuthorizationCode(t *testing.T, router http.Handler,
	client *authorization.Client, code, verifier string) tokenResponse {
	t.Helper()

	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {client.ID},
		"redirect_uri":  {client.RedirectURIs[0]},
		"code":          {code},
		"code_verifier": {verifier},
	}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "same-origin")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var tokens tokenResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &tokens))
	require.NotEmpty(t, tokens.AccessToken)

	return tokens
}
