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
	"testing"
	"time"

	"github.com/Marvin348/auth-service/internal/authorization"
	"github.com/Marvin348/auth-service/internal/oauthflow"
	"github.com/Marvin348/auth-service/internal/session"
	"github.com/Marvin348/auth-service/internal/tests/testutil"
	"github.com/Marvin348/auth-service/internal/user"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

func TestStartGitHubLogin(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)

	rec := startLoginWithGitHub(t, mux, "")
	res := rec.Result()
	defer res.Body.Close()

	require.Equal(t, http.StatusFound, res.StatusCode)

	loc, err := res.Location()
	require.NoError(t, err)
	assert.Equal(t, "github.com", loc.Host)
	assert.Equal(t, "/login/oauth/authorize", loc.Path)

	state := loc.Query().Get("state")
	require.NotEmpty(t, state)

	assert.NotEmpty(t, loc.Query().Get("code_challenge"))

	var bindingCookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "trest_oauth_binding" {
			bindingCookie = c
			break
		}
	}

	require.NotNil(t, bindingCookie)
	assert.NotEmpty(t, bindingCookie.Value)
	assert.Equal(t, "/auth/github/callback", bindingCookie.Path)
	assert.Equal(t, 600, bindingCookie.MaxAge)
	assert.True(t, bindingCookie.HttpOnly)
	assert.Equal(t, http.SameSiteLaxMode, bindingCookie.SameSite)

	ctx := context.Background()

	// redis check
	stateHash := sha256.Sum256([]byte(state))
	redisKey := fmt.Sprintf("oauth:github:%s", hex.EncodeToString(stateHash[:]))

	rawFlow, err := redisClient.Get(ctx, redisKey).Bytes()
	require.NoError(t, err, "expected OAuthFlow to be stored in Redis under hashed state key")

	var storedFlow oauthflow.OAuthFlow
	require.NoError(t, json.Unmarshal(rawFlow, &storedFlow))

	assert.Equal(t, bindingCookie.Value, storedFlow.BrowserBinding)
	assert.NotEmpty(t, storedFlow.CodeVerifier)
	assert.Empty(t, storedFlow.PendingAuthorizationID)

	assert.Equal(t,
		oauth2.S256ChallengeFromVerifier(storedFlow.CodeVerifier),
		loc.Query().Get("code_challenge"),
	)

	ttl, err := redisClient.TTL(ctx, redisKey).Result()
	require.NoError(t, err)
	assert.Greater(t, ttl, 580*time.Second)
	assert.LessOrEqual(t, ttl, 600*time.Second)
}

func TestStartGitHubLoginKeepsPendingAuthorization(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	flowID := createPendingLogin(t, redisClient)

	rec := startLoginWithGitHub(t, mux, flowID)
	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
	location, err := rec.Result().Location()
	require.NoError(t, err)
	require.Equal(t, "github.com", location.Host)
	require.Empty(t, location.Query().Get("flow_id"), "keep the pending flow ID on the server")
	state := location.Query().Get("state")
	require.NotEmpty(t, state)

	key := fmt.Sprintf("oauth:github:%x", sha256.Sum256([]byte(state)))
	data, err := redisClient.Get(context.Background(), key).Bytes()
	require.NoError(t, err)
	var flow oauthflow.OAuthFlow
	require.NoError(t, json.Unmarshal(data, &flow))
	require.Equal(t, flowID, flow.PendingAuthorizationID)
	_, err = authorization.NewPendingRepository(redisClient).Get(context.Background(), flowID)
	require.NoError(t, err, "starting GitHub login must not consume the pending authorization")
}

func TestStartGitHubLoginCreatesFreshFlow(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)

	first := startLoginWithGitHub(t, mux, "")
	second := startLoginWithGitHub(t, mux, "")

	require.Equal(t, http.StatusFound, first.Code)
	require.Equal(t, http.StatusFound, second.Code)

	firstURL, err := first.Result().Location()
	require.NoError(t, err)

	secondURL, err := second.Result().Location()
	require.NoError(t, err)

	require.NotEqual(t, firstURL.Query().Get("state"), secondURL.Query().Get("state"))
	require.NotEqual(t, firstURL.Query().Get("code_challenge"), secondURL.Query().Get("code_challenge"))

	firstCookies, secondCookies := first.Result().Cookies(), second.Result().Cookies()
	require.Len(t, firstCookies, 1)
	require.Len(t, secondCookies, 1)
	require.NotEqual(t, firstCookies[0].Value, secondCookies[0].Value)

	count, err := redisClient.DBSize(context.Background()).Result()
	require.NoError(t, err)
	require.EqualValues(t, 2, count)
}

func TestStartGitHubLoginSetsSecureCookie(t *testing.T) {
	mux, _ := newLoginTestRouter(t, true)

	rec := startLoginWithGitHub(t, mux, "")
	require.Equal(t, http.StatusFound, rec.Code)

	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	require.Equal(t, "trest_oauth_binding", cookies[0].Name)
	require.True(t, cookies[0].Secure)
}

func TestStartGitHubLoginFailsWhenFlowCannotBeSaved(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	err := redisClient.Do(context.Background(), "ACL", "SETUSER", "default", "-set").Err()
	require.NoError(t, err)

	rec := startLoginWithGitHub(t, mux, "")
	require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"error":{"code":"INTERNAL_ERROR","message":"Internal server error"}}`, rec.Body.String())

	require.Empty(t, rec.Header().Get("Location"))
	require.Empty(t, rec.Result().Cookies())

	count, err := redisClient.DBSize(context.Background()).Result()
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestGitHubCallback(t *testing.T) {
	ctx := testutil.NewGitHubMockContext(t, mockGitHubLogin)
	mux, redisClient := newLoginTestRouter(t, false)
	state, bindingCookie := prepareGitHubCallback(t, mux, "")

	req := httptest.NewRequest(
		http.MethodGet,
		"/auth/github/callback?code=test-code&state="+state,
		nil,
	).WithContext(ctx)

	req.AddCookie(bindingCookie)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var response user.LoginResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.NotZero(t, response.UserID)

	var email, githubID string
	err := testDB.QueryRow(ctx, `
		SELECT u.email, i.provider_user_id
		FROM users u
		JOIN user_identities i ON i.user_id = u.id
		WHERE u.id = $1 AND i.provider = 'github'
	`, response.UserID).Scan(&email, &githubID)
	require.NoError(t, err)
	require.Equal(t, "github@example.com", email)
	require.Equal(t, "12345", githubID)

	var sessionCookie, deletedBinding *http.Cookie
	for _, cookie := range rec.Result().Cookies() {
		switch cookie.Name {
		case "trest_session":
			sessionCookie = cookie
		case "trest_oauth_binding":
			deletedBinding = cookie
		}
	}

	require.NotNil(t, sessionCookie)
	require.NotEmpty(t, sessionCookie.Value)
	require.True(t, sessionCookie.HttpOnly)
	require.NotNil(t, deletedBinding)
	require.Empty(t, deletedBinding.Value)
	require.Equal(t, -1, deletedBinding.MaxAge)
	require.Equal(t, bindingCookie.Path, deletedBinding.Path)

	sessionKey := fmt.Sprintf("session:%x", sha256.Sum256([]byte(sessionCookie.Value)))
	rawSession, err := redisClient.Get(ctx, sessionKey).Bytes()
	require.NoError(t, err)

	var savedSession session.Session
	require.NoError(t, json.Unmarshal(rawSession, &savedSession))
	require.Equal(t, response.UserID, savedSession.UserID)
	require.WithinDuration(t, savedSession.ExpiresAt, sessionCookie.Expires, time.Second)

	ttl, err := redisClient.TTL(ctx, sessionKey).Result()
	require.NoError(t, err)
	require.Positive(t, ttl)

	flowKey := fmt.Sprintf("oauth:github:%x", sha256.Sum256([]byte(state)))
	exists, err := redisClient.Exists(ctx, flowKey).Result()
	require.NoError(t, err)
	require.Zero(t, exists, "OAuth flow must be consumed after the callback")
}

func TestGitHubCallbackResumesAuthorization(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	flowID := createPendingLogin(t, redisClient)
	ctx := testutil.NewGitHubMockContext(t, mockGitHubLogin)
	state, binding := prepareGitHubCallback(t, mux, flowID)

	rec := completeGitHubCallback(t, mux, ctx, state, binding)
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
	location, err := rec.Result().Location()
	require.NoError(t, err)
	require.Equal(t, "/oauth/resume", location.Path)
	require.Equal(t, flowID, location.Query().Get("flow_id"))

	var sessionCookie, deletedBinding *http.Cookie
	for _, cookie := range rec.Result().Cookies() {
		switch cookie.Name {
		case "trest_session":
			sessionCookie = cookie
		case "trest_oauth_binding":
			deletedBinding = cookie
		}
	}
	require.NotNil(t, sessionCookie)
	require.NotEmpty(t, sessionCookie.Value)
	require.NotNil(t, deletedBinding)
	require.Equal(t, -1, deletedBinding.MaxAge)
	require.Empty(t, deletedBinding.Value)

	saved, err := session.NewService(session.NewRepository(redisClient)).GetByID(ctx, sessionCookie.Value)
	require.NoError(t, err, "session must exist before redirecting to resume")
	githubUser, err := user.NewRepository(testDB).FindByIdentity(ctx, "github", "12345")
	require.NoError(t, err)
	require.Equal(t, githubUser.ID, saved.UserID)
	assertLoginSessionCount(t, redisClient, 1)
	_, err = authorization.NewPendingRepository(redisClient).Get(ctx, flowID)
	require.NoError(t, err, "callback must leave the pending authorization for resume")
	key := fmt.Sprintf("oauth:github:%x", sha256.Sum256([]byte(state)))
	exists, err := redisClient.Exists(ctx, key).Result()
	require.NoError(t, err)
	require.Zero(t, exists, "GitHub state must be consumed")
}

func TestGitHubCallbackRejectsMissingInput(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	ctx := testutil.NewGitHubMockContext(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected GitHub request: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	})
	binding := &http.Cookie{Name: "trest_oauth_binding", Value: "test-binding"}

	for _, tc := range []struct {
		name    string
		query   string
		cookie  *http.Cookie
		message string
	}{
		{"missing code", "state=test-state", binding, "Invalid OAuth callback"},
		{"missing state", "code=test-code", binding, "Invalid OAuth callback"},
		{"missing binding", "code=test-code&state=test-state", nil, "Invalid OAuth browser binding"},
		{"empty binding", "code=test-code&state=test-state", &http.Cookie{Name: "trest_oauth_binding"}, "Invalid OAuth browser binding"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/auth/github/callback?"+tc.query, nil).WithContext(ctx)
			if tc.cookie != nil {
				req.AddCookie(tc.cookie)
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			assertLoginError(t, rec, http.StatusBadRequest, apperror.Validation, tc.message)
		})
	}
	assertGitHubUserCount(t, 0)
	assertLoginSessionCount(t, redisClient, 0)
}

func TestGitHubCallbackRejectsWrongBinding(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	state, binding := prepareGitHubCallback(t, mux, "")
	binding.Value = "wrong-binding"
	ctx := testutil.NewGitHubMockContext(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected GitHub request: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	})

	rec := completeGitHubCallback(t, mux, ctx, state, binding)

	assertLoginError(t, rec, http.StatusBadRequest, apperror.Validation, "Invalid or expired OAuth flow")
	assertGitHubUserCount(t, 0)
	assertLoginSessionCount(t, redisClient, 0)
}

func TestGitHubCallbackRejectsUnknownOrExpiredState(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	state, binding := prepareGitHubCallback(t, mux, "")
	ctx := testutil.NewGitHubMockContext(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected GitHub request: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	})
	flowKey := fmt.Sprintf("oauth:github:%x", sha256.Sum256([]byte(state)))
	// Expire the flow immediately, without waiting in the test.
	expired, err := redisClient.Expire(ctx, flowKey, -time.Second).Result()
	require.NoError(t, err)
	require.True(t, expired)

	for _, tc := range []struct{ name, state string }{
		{"unknown state", "unknown-state"},
		{"expired state", state},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := completeGitHubCallback(t, mux, ctx, tc.state, binding)
			assertLoginError(t, rec, http.StatusBadRequest, apperror.Validation, "Invalid or expired OAuth flow")
		})
	}
	assertGitHubUserCount(t, 0)
	assertLoginSessionCount(t, redisClient, 0)
}

func TestGitHubCallbackLogsInExistingUserAndRejectsReplay(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	ctx := testutil.NewGitHubMockContext(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/user/emails" {
			t.Error("existing identity must not require another email lookup")
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		mockGitHubLogin(w, r)
	})
	existing, err := user.NewRepository(testDB).CreateWithIdentity(ctx, "existing@example.com", "github", "12345")
	require.NoError(t, err)
	state, binding := prepareGitHubCallback(t, mux, "")

	rec := completeGitHubCallback(t, mux, ctx, state, binding)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var response user.LoginResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, existing.ID, response.UserID)

	replay := completeGitHubCallback(t, mux, ctx, state, binding)
	assertLoginError(t, replay, http.StatusBadRequest, apperror.Validation, "Invalid or expired OAuth flow")
	assertGitHubUserCount(t, 1)
	assertLoginSessionCount(t, redisClient, 1)
}

func TestGitHubCallbackRejectsGitHubFailures(t *testing.T) {
	for _, tc := range []struct {
		name       string
		path       string
		status     int
		body       string
		wantStatus int
		wantCode   apperror.Code
		message    string
	}{
		{"token exchange fails", "/login/oauth/access_token", 400, `{"error":"invalid_grant"}`, 500, apperror.Internal, "Internal server error"},
		{"user lookup fails", "/user", 502, `{}`, 500, apperror.Internal, "Internal server error"},
		{"email lookup fails", "/user/emails", 502, `{}`, 500, apperror.Internal, "Internal server error"},
		{"email is not verified", "/user/emails", 200, `[{"email":"github@example.com","primary":true,"verified":false}]`, 400, apperror.Validation, "A verified GitHub email is required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mux, redisClient := newLoginTestRouter(t, false)
			ctx := testutil.NewGitHubMockContext(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == tc.path {
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
					return
				}
				mockGitHubLogin(w, r)
			})
			state, binding := prepareGitHubCallback(t, mux, "")

			rec := completeGitHubCallback(t, mux, ctx, state, binding)

			assertLoginError(t, rec, tc.wantStatus, tc.wantCode, tc.message)
			assertGitHubUserCount(t, 0)
			assertLoginSessionCount(t, redisClient, 0)
		})
	}
}

func TestGitHubCallbackRollsBackWhenIdentityInsertFails(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	ctx := testutil.NewGitHubMockContext(t, mockGitHubLogin)

	// Force the second INSERT to fail after the user has been inserted.
	_, err := testDB.Exec(ctx, `
		ALTER TABLE user_identities
		ADD CONSTRAINT github_test_failure CHECK (false)
	`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := testDB.Exec(context.Background(), "ALTER TABLE user_identities DROP CONSTRAINT IF EXISTS github_test_failure")
		require.NoError(t, err)
	})
	state, binding := prepareGitHubCallback(t, mux, "")

	rec := completeGitHubCallback(t, mux, ctx, state, binding)

	assertLoginError(t, rec, http.StatusInternalServerError, apperror.Internal, "Internal server error")
	assertGitHubUserCount(t, 0)
	assertLoginSessionCount(t, redisClient, 0)
}

func mockGitHubLogin(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/login/oauth/access_token":
		_, _ = w.Write([]byte(`{"access_token":"test-token","token_type":"Bearer"}`))
	case "/user":
		_, _ = w.Write([]byte(`{"id":12345,"login":"test-user"}`))
	case "/user/emails":
		_, _ = w.Write([]byte(`[{"email":"github@example.com","primary":true,"verified":true}]`))
	default:
		http.NotFound(w, r)
	}
}

func completeGitHubCallback(t *testing.T, mux http.Handler, ctx context.Context, state string, binding *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/auth/github/callback?code=test-code&state="+state, nil).WithContext(ctx)
	req.AddCookie(binding)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func assertGitHubUserCount(t *testing.T, want int) {
	t.Helper()

	var users, identities int
	err := testDB.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM users),
		       (SELECT count(*) FROM user_identities)
	`).Scan(&users, &identities)
	require.NoError(t, err)
	require.Equal(t, want, users, "users row count")
	require.Equal(t, want, identities, "user_identities row count")
}

func prepareGitHubCallback(
	t *testing.T,
	mux http.Handler,
	flowID string,
) (string, *http.Cookie) {
	t.Helper()

	rec := startLoginWithGitHub(t, mux, flowID)
	require.Equal(t, http.StatusFound, rec.Code)

	res := rec.Result()
	defer res.Body.Close()

	loc, err := res.Location()
	require.NoError(t, err)

	state := loc.Query().Get("state")
	require.NotEmpty(t, state)

	for _, cookie := range res.Cookies() {
		if cookie.Name == "trest_oauth_binding" {
			return state, cookie
		}
	}

	t.Fatal("OAuth binding cookie not found")
	return "", nil
}

func startLoginWithGitHub(t *testing.T, mux http.Handler, flowID string) *httptest.ResponseRecorder {
	t.Helper()

	target := "/auth/github"
	if flowID != "" {
		target += "?flow_id=" + url.QueryEscape(flowID)
	}
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)
	return rec
}
