package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/Marvin348/bff-service/internal/app"
	"github.com/Marvin348/bff-service/internal/auth"
	"github.com/Marvin348/bff-service/internal/oauthflow"
	"github.com/Marvin348/bff-service/internal/proxy"
	"github.com/Marvin348/bff-service/internal/tests/testutil"
	"github.com/Marvin348/bff-service/internal/transport"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

func TestStartTrestLogin(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, true, "")

	rec := startLoginWithTrest(t, mux)
	res := rec.Result()
	defer res.Body.Close()

	require.Equal(t, http.StatusFound, res.StatusCode)

	loc, err := res.Location()
	require.NoError(t, err)
	assert.Equal(t, "/oauth/authorize", loc.Path)

	state := loc.Query().Get("state")
	clientID := loc.Query().Get("client_id")

	require.NotEmpty(t, state)
	assert.Equal(t, "test-client", clientID)

	var bindingCookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "trest_bff_oauth_binding" {
			bindingCookie = c
			break
		}
	}

	require.NotNil(t, bindingCookie)
	assert.NotEmpty(t, bindingCookie.Value)
	assert.Equal(t, "/auth/trest/callback", bindingCookie.Path)
	assert.Equal(t, 600, bindingCookie.MaxAge)
	assert.True(t, bindingCookie.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, bindingCookie.SameSite)
	assert.True(t, bindingCookie.Secure)

	ctx := context.Background()

	// redis check
	stateHash := sha256.Sum256([]byte(state))
	redisKey := fmt.Sprintf("oauth:trest:%s", hex.EncodeToString(stateHash[:]))

	sess, err := redisClient.Get(ctx, redisKey).Bytes()
	require.NoError(t, err, "expected OAuthFlow to be stored in Redis under hashed state key")

	var storedFlow oauthflow.OAuthFlow
	require.NoError(t, json.Unmarshal(sess, &storedFlow))

	assert.Equal(t, bindingCookie.Value, storedFlow.BrowserBinding)
	assert.NotEmpty(t, storedFlow.CodeVerifier)

	assert.Equal(t,
		oauth2.S256ChallengeFromVerifier(storedFlow.CodeVerifier),
		loc.Query().Get("code_challenge"),
	)

	ttl, err := redisClient.TTL(ctx, redisKey).Result()
	require.NoError(t, err)
	assert.Greater(t, ttl, 580*time.Second)
	assert.LessOrEqual(t, ttl, 600*time.Second)
}

func TestStartTrestLoginCreatesFreshFlow(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, true, "")

	firstURL, firstCookie := readTrestLogin(t, startLoginWithTrest(t, mux))
	secondURL, secondCookie := readTrestLogin(t, startLoginWithTrest(t, mux))

	firstState := firstURL.Query().Get("state")
	secondState := secondURL.Query().Get("state")

	require.NotEqual(t, firstState, secondState)
	require.NotEqual(t, firstCookie.Value, secondCookie.Value)
	require.NotEqual(t, firstURL.Query().Get("code_challenge"), secondURL.Query().Get("code_challenge"))

	firstFlow := storedTrestFlow(t, redisClient, firstState)
	secondFlow := storedTrestFlow(t, redisClient, secondState)
	require.Equal(t, firstCookie.Value, firstFlow.BrowserBinding)
	require.Equal(t, secondCookie.Value, secondFlow.BrowserBinding)
	require.Equal(t, oauth2.S256ChallengeFromVerifier(firstFlow.CodeVerifier), firstURL.Query().Get("code_challenge"))
	require.Equal(t, oauth2.S256ChallengeFromVerifier(secondFlow.CodeVerifier), secondURL.Query().Get("code_challenge"))

	count, err := redisClient.DBSize(t.Context()).Result()
	require.NoError(t, err)
	require.EqualValues(t, 2, count)
}

func TestStartTrestLoginFailsWhenFlowCannotBeSaved(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, true, "")
	err := redisClient.Do(t.Context(), "ACL", "SETUSER", "default", "-set").Err()
	require.NoError(t, err)

	rec := startLoginWithTrest(t, mux)
	require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"error":{"code":"INTERNAL_ERROR","message":"Internal server error"}}`, rec.Body.String())
	require.Empty(t, rec.Header().Get("Location"))
	require.Empty(t, rec.Result().Cookies())

	count, err := redisClient.DBSize(t.Context()).Result()
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestStartTrestLoginAllowsInsecureCookieInDevelopment(t *testing.T) {
	mux, _ := newLoginTestRouter(t, false, "")

	_, cookie := readTrestLogin(t, startLoginWithTrest(t, mux))
	require.False(t, cookie.Secure)
	require.True(t, cookie.HttpOnly)
	require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
}

func readTrestLogin(t *testing.T, rec *httptest.ResponseRecorder) (*url.URL, *http.Cookie) {
	t.Helper()
	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
	res := rec.Result()
	defer res.Body.Close()

	location, err := res.Location()
	require.NoError(t, err)
	require.NotEmpty(t, location.Query().Get("state"))
	require.NotEmpty(t, location.Query().Get("code_challenge"))

	cookies := res.Cookies()
	require.Len(t, cookies, 1)
	require.Equal(t, "trest_bff_oauth_binding", cookies[0].Name)
	require.NotEmpty(t, cookies[0].Value)

	return location, cookies[0]
}

func storedTrestFlow(t *testing.T, redisClient *redis.Client, state string) oauthflow.OAuthFlow {
	t.Helper()
	key := fmt.Sprintf("oauth:trest:%x", sha256.Sum256([]byte(state)))
	data, err := redisClient.Get(t.Context(), key).Bytes()
	require.NoError(t, err)
	var flow oauthflow.OAuthFlow
	require.NoError(t, json.Unmarshal(data, &flow))
	return flow
}

func newLoginTestRouter(
	t *testing.T,
	secureCookies bool,
	tokenURL string,
) (http.Handler, *redis.Client) {
	t.Helper()

	return newBFFTestRouter(
		t,
		secureCookies,
		tokenURL,
		"http://project-service.invalid",
	)
}

func newBFFTestRouter(
	t *testing.T,
	secureCookies bool,
	tokenURL string,
	projectServiceURL string,
) (http.Handler, *redis.Client) {
	t.Helper()

	redisClient := testutil.StartRedis(t)
	client := auth.NewClient(
		"test-client",
		"test-secret",
		"http://localhost/auth/trest/callback",
		"https://example.com/oauth/authorize",
		tokenURL,
		strings.TrimSuffix(tokenURL, "/oauth/token")+"/oauth/revoke",
		[]string{
			"projects:read",
			"projects:write",
			"applications:read",
			"applications:write",
			"deployments:read",
			"deployments:write",
			"offline_access",
		},
	)

	encryptionKey := []byte("0123456789abcdef0123456789abcdef")
	keyID := "test-key-v1"

	mux := http.NewServeMux()

	projectProxy, err := proxy.New(projectServiceURL)
	require.NoError(t, err)
	app.RegisterRoutes(mux, redisClient, client, secureCookies, encryptionKey, keyID, projectProxy)
	return transport.CSRF(mux), redisClient
}

func mockAuthServer(t *testing.T) *httptest.Server {
	t.Helper()

	return mockAuthServerWithRefresh(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "test-refresh-token", r.PostFormValue("refresh_token"))
		writeTestTokens(t, w, "refreshed-access-token", "test-refresh-token")
	})
}

func mockAuthServerWithRefresh(t *testing.T, refresh http.HandlerFunc) *httptest.Server {
	t.Helper()

	return newAuthTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.PostFormValue("grant_type") == "refresh_token" {
			refresh(w, r)
			return
		}
		writeTestTokens(t, w, "test-access-token", "test-refresh-token")
	}, nil)
}

func writeTestTokens(t *testing.T, w http.ResponseWriter, accessToken, refreshToken string) {
	t.Helper()

	w.Header().Set("Content-Type", "application/json")
	err := json.NewEncoder(w).Encode(map[string]any{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"token_type":    "Bearer",
		"expires_in":    900,
	})
	assert.NoError(t, err)
}

func newAuthTestServer(
	t *testing.T,
	tokenHandler http.HandlerFunc,
	revokeHandler http.HandlerFunc,
) *httptest.Server {
	t.Helper()

	mock := http.NewServeMux()
	mock.HandleFunc("POST /oauth/token", tokenHandler)

	if revokeHandler != nil {
		mock.HandleFunc("POST /oauth/revoke", revokeHandler)
	}

	server := httptest.NewServer(mock)
	t.Cleanup(server.Close)

	return server
}

func startLoginWithTrest(t *testing.T, mux http.Handler) *httptest.ResponseRecorder {
	t.Helper()

	target := "/auth/trest"

	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)
	return rec
}

func prepareTrestCallback(t *testing.T, mux http.Handler) (string, *http.Cookie) {
	t.Helper()

	rec := startLoginWithTrest(t, mux)
	require.Equal(t, http.StatusFound, rec.Code)

	res := rec.Result()
	defer res.Body.Close()

	loc, err := res.Location()
	require.NoError(t, err)

	state := loc.Query().Get("state")
	require.NotEmpty(t, state)

	for _, cookie := range res.Cookies() {
		if cookie.Name == "trest_bff_oauth_binding" {
			return state, cookie
		}
	}

	t.Fatal("OAuth bff binding cookie not found")
	return "", nil
}
