package integration

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Marvin348/auth-service/internal/authorization"
	"github.com/Marvin348/auth-service/internal/session"
	"github.com/Marvin348/auth-service/internal/transport"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

func TestAuthorizeWithSession(t *testing.T) {
	ctx := context.Background()

	router, redisClient := newLoginTestRouter(t, true)
	oauthClient := createOAuthClient(t)

	var userID uuid.UUID
	err := testDB.QueryRow(ctx, `
		INSERT INTO users (email) VALUES ('authorize@example.com') RETURNING id
	`).Scan(&userID)
	require.NoError(t, err)
	sessionCookie := createAuthenticatedSession(t, redisClient, userID)

	flow := startAuthorization(t, router, oauthClient, sessionCookie)

	require.Equal(t, "/consent", flow.RedirectURL.Path)
	require.Empty(t, flow.RedirectURL.Host)
	require.Equal(t, "/", flow.BindingCookie.Path)
	require.True(t, flow.BindingCookie.HttpOnly)
	require.True(t, flow.BindingCookie.Secure)
	require.Equal(t, http.SameSiteLaxMode, flow.BindingCookie.SameSite)
	require.Equal(t, 600, flow.BindingCookie.MaxAge)

	pending, err := authorization.NewPendingRepository(redisClient).Get(ctx, flow.ID)
	require.NoError(t, err)
	require.Equal(t, authorization.PurposeConsent, pending.Purpose)
	require.Equal(t, userID.String(), pending.UserID)
	require.Equal(t, flow.BindingCookie.Value, pending.BrowserBinding)

	query, err := url.ParseQuery(pending.Query)
	require.NoError(t, err)
	require.Equal(t, oauthClient.ID, query.Get("client_id"))
	require.Equal(t, oauthClient.RedirectURIs[0], query.Get("redirect_uri"))
	require.Equal(t, "code", query.Get("response_type"))
	require.Equal(t, strings.Join(oauthClient.Scopes, " "), query.Get("scope"))
	require.Equal(t, flow.State, query.Get("state"))
	require.Equal(t, oauth2.S256ChallengeFromVerifier(flow.CodeVerifier), query.Get("code_challenge"))
	require.Equal(t, "S256", query.Get("code_challenge_method"))

	key := fmt.Sprintf("oauth:pending:%x", sha256.Sum256([]byte(flow.ID)))
	ttl, err := redisClient.TTL(ctx, key).Result()
	require.NoError(t, err)
	require.Greater(t, ttl, 9*time.Minute)
	require.LessOrEqual(t, ttl, 10*time.Minute)
}

func TestAuthorizeWithoutValidSession(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client := createOAuthClient(t)

	for _, tc := range []struct {
		name   string
		cookie *http.Cookie
	}{
		{"missing cookie", nil},
		{"empty cookie", &http.Cookie{Name: transport.SessionCookieName}},
		{"unknown session", &http.Cookie{Name: transport.SessionCookieName, Value: "unknown-session"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			flow := startAuthorization(t, router, client, tc.cookie)
			assertLoginAuthorization(t, redisClient, flow)
			require.False(t, flow.BindingCookie.Secure)
		})
	}
	assertLoginSessionCount(t, redisClient, 0)
}

func TestAuthorizeWithExpiredSession(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client := createOAuthClient(t)
	// Keep the Redis entry alive so the service must check ExpiresAt itself.
	err := session.NewRepository(redisClient).Save(context.Background(), "expired-session",
		session.Session{ExpiresAt: time.Now().Add(-time.Minute)}, time.Minute)
	require.NoError(t, err)
	cookie := &http.Cookie{Name: transport.SessionCookieName, Value: "expired-session"}

	flow := startAuthorization(t, router, client, cookie)

	assertLoginAuthorization(t, redisClient, flow)
}

func TestAuthorizeCreatesFreshPending(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client := createOAuthClient(t)

	first := startAuthorization(t, router, client, nil)
	second := startAuthorization(t, router, client, nil)

	require.NotEqual(t, first.ID, second.ID)
	require.NotEqual(t, first.BindingCookie.Value, second.BindingCookie.Value)
	assertLoginAuthorization(t, redisClient, first)
	assertLoginAuthorization(t, redisClient, second)

	keys, err := redisClient.Keys(context.Background(), "oauth:pending:*").Result()
	require.NoError(t, err)
	require.Len(t, keys, 2)
}

func TestAuthorizeRejectsUntrustedClientOrRedirect(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client := createOAuthClient(t)

	for _, tc := range []struct {
		name      string
		parameter string
		value     string
		status    int
		errorCode string
	}{
		{"missing client", "client_id", "", http.StatusUnauthorized, "invalid_client"},
		{"unknown client", "client_id", "00000000-0000-0000-0000-000000000001", http.StatusUnauthorized, "invalid_client"},
		{"unregistered redirect", "redirect_uri", "https://untrusted.example/callback", http.StatusBadRequest, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query := authorizationQuery(client, oauth2.GenerateVerifier())
			query.Set(tc.parameter, tc.value)

			rec := requestAuthorization(t, router, query, nil)

			require.Equal(t, tc.status, rec.Code, rec.Body.String())
			require.Empty(t, rec.Header().Get("Location"), "never redirect to an unvalidated callback")
			require.Empty(t, rec.Result().Cookies())

			var response struct {
				Error string `json:"error"`
			}

			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
			require.Equal(t, tc.errorCode, response.Error)
		})
	}

	count, err := redisClient.DBSize(context.Background()).Result()
	require.NoError(t, err)
	require.Zero(t, count, "invalid requests must not create pending flows or tokens")
}

func TestAuthorizeRejectsInvalidRequest(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client := createOAuthClient(t)

	for _, tc := range []struct {
		name      string
		parameter string
		value     string
		errorCode string
	}{
		{"ungranted scope", "scope", "admin", "invalid_scope"},
		{"missing response type", "response_type", "", "unsupported_response_type"},
		{"unsupported response type", "response_type", "token", "unsupported_response_type"},
		{"missing state", "state", "", "invalid_state"},
		{"weak state", "state", "short", "invalid_state"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query := authorizationQuery(client, oauth2.GenerateVerifier())
			query.Set(tc.parameter, tc.value)

			rec := requestAuthorization(t, router, query, nil)

			assertAuthorizeErrorRedirect(t, rec, client, tc.errorCode)
			location, err := rec.Result().Location()
			require.NoError(t, err)
			require.Equal(t, query.Get("state"), location.Query().Get("state"))
		})
	}

	count, err := redisClient.DBSize(context.Background()).Result()
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestAuthorizeFailsWhenRedisFails(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command string
		cookie  *http.Cookie
	}{
		{"session lookup fails", "-get", &http.Cookie{Name: transport.SessionCookieName, Value: "test-session"}},
		{"saving pending flow fails", "-set", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router, redisClient := newLoginTestRouter(t, false)
			client := createOAuthClient(t)

			err := redisClient.Do(context.Background(), "ACL", "SETUSER", "default", tc.command).Err()
			require.NoError(t, err)

			query := authorizationQuery(client, oauth2.GenerateVerifier())

			rec := requestAuthorization(t, router, query, tc.cookie)

			assertAuthorizeErrorRedirect(t, rec, client, "server_error")
			count, err := redisClient.DBSize(context.Background()).Result()
			require.NoError(t, err)
			require.Zero(t, count)
		})
	}
}

func assertLoginAuthorization(t *testing.T, redisClient *redis.Client, flow authorizationFlow) {
	t.Helper()

	require.Equal(t, "/login", flow.RedirectURL.Path)
	require.Empty(t, flow.RedirectURL.Host)
	pending, err := authorization.NewPendingRepository(redisClient).Get(context.Background(), flow.ID)
	require.NoError(t, err)
	require.Equal(t, authorization.PurposeLogin, pending.Purpose)
	require.Empty(t, pending.UserID)
	require.Equal(t, flow.BindingCookie.Value, pending.BrowserBinding)
	query, err := url.ParseQuery(pending.Query)
	require.NoError(t, err)
	require.Equal(t, flow.State, query.Get("state"))
	require.Equal(t, oauth2.S256ChallengeFromVerifier(flow.CodeVerifier), query.Get("code_challenge"))
}

func assertAuthorizeErrorRedirect(t *testing.T, rec *httptest.ResponseRecorder,
	client *authorization.Client, errorCode string) {
	t.Helper()

	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
	location, err := rec.Result().Location()
	require.NoError(t, err)
	callback, err := url.Parse(client.RedirectURIs[0])
	require.NoError(t, err)
	require.Equal(t, callback.Scheme, location.Scheme)
	require.Equal(t, callback.Host, location.Host)
	require.Equal(t, callback.Path, location.Path)
	require.Equal(t, errorCode, location.Query().Get("error"))
	require.Empty(t, location.Query().Get("code"))
	require.Empty(t, location.Query().Get("flow_id"))
	require.Empty(t, rec.Result().Cookies())
}
