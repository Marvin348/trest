package integration

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Marvin348/internal/app"
	"github.com/Marvin348/internal/session"
	"github.com/Marvin348/internal/tests/testutil"
	"github.com/Marvin348/internal/user"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

const (
	loginTestEmail    = "testemail@gmail.com"
	loginTestPassword = "TestPassword123!"
)

func TestLoginWithPassword(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	registered := createLoginTestUser(t, mux)

	rec := loginWithPassword(t, mux, map[string]any{
		"email":    loginTestEmail,
		"password": loginTestPassword,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))

	var response user.LoginResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, registered.ID, response.UserID)

	cookie := loginSessionCookie(t, rec)
	require.True(t, cookie.HttpOnly)
	require.False(t, cookie.Secure)
	require.Equal(t, "/", cookie.Path)
	require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
	require.True(t, cookie.Expires.After(time.Now()))
	require.NotContains(t, rec.Body.String(), cookie.Value)
	require.NotContains(t, rec.Body.String(), loginTestPassword)

	ctx := context.Background()
	sessionKey := fmt.Sprintf("session:%x", sha256.Sum256([]byte(cookie.Value)))
	data, err := redisClient.Get(ctx, sessionKey).Result()
	require.NoError(t, err)

	var savedSession session.Session
	require.NoError(t, json.Unmarshal([]byte(data), &savedSession))
	require.Equal(t, registered.ID, savedSession.UserID)
	require.False(t, savedSession.CreatedAt.IsZero())
	require.WithinDuration(t, savedSession.ExpiresAt, cookie.Expires, time.Second)

	ttl, err := redisClient.TTL(ctx, sessionKey).Result()
	require.NoError(t, err)
	require.Positive(t, ttl)
	assertLoginSessionCount(t, redisClient, 1)
}

func TestLoginWithPasswordNormalizesEmail(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	registered := createLoginTestUser(t, mux)

	rec := loginWithPassword(t, mux, map[string]any{
		"email":    "  " + strings.ToUpper(loginTestEmail) + "  ",
		"password": loginTestPassword,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var response user.LoginResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, registered.ID, response.UserID)
	loginSessionCookie(t, rec)
	assertLoginSessionCount(t, redisClient, 1)
}

func TestLoginWithPasswordRejectsInvalidCredentials(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	createLoginTestUser(t, mux)

	for _, tc := range []struct {
		name     string
		email    string
		password string
	}{
		{"wrong password", loginTestEmail, "wrong"},
		{"unknown email", "missing@gmail.com", loginTestPassword},
		{"password case is preserved", loginTestEmail, strings.ToLower(loginTestPassword)},
		{"password whitespace is preserved", loginTestEmail, " " + loginTestPassword + " "},
		{"maximum password length reaches authentication", loginTestEmail, strings.Repeat("a", 128)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := loginWithPassword(t, mux, map[string]any{
				"email":    tc.email,
				"password": tc.password,
			})
			assertLoginError(t, rec, http.StatusUnauthorized, apperror.Unauthorized, "Invalid email or password")
			assertLoginSessionCount(t, redisClient, 0)
		})
	}
}

func TestLoginWithPasswordRejectsUserWithoutCredentials(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	_, err := testDB.Exec(context.Background(), "INSERT INTO users (email) VALUES ($1)", loginTestEmail)
	require.NoError(t, err)

	rec := loginWithPassword(t, mux, map[string]any{
		"email":    loginTestEmail,
		"password": loginTestPassword,
	})
	assertLoginError(t, rec, http.StatusUnauthorized, apperror.Unauthorized, "Invalid email or password")
	assertLoginSessionCount(t, redisClient, 0)
}

func TestLoginWithPasswordRejectsInvalidInput(t *testing.T) {
	testutil.ResetDB(t, testDB)
	mux := newTestRouter()

	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{"missing email", map[string]any{"password": loginTestPassword}},
		{"blank email", map[string]any{"email": "   ", "password": loginTestPassword}},
		{"invalid email", map[string]any{"email": "not-an-email", "password": loginTestPassword}},
		{"email too long", map[string]any{"email": strings.Repeat("a", 255) + "@gmail.com", "password": loginTestPassword}},
		{"missing password", map[string]any{"email": loginTestEmail}},
		{"empty password", map[string]any{"email": loginTestEmail, "password": ""}},
		{"password too long", map[string]any{"email": loginTestEmail, "password": strings.Repeat("a", 129)}},
		{"null body", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := loginWithPassword(t, mux, tc.body)
			assertLoginError(t, rec, http.StatusBadRequest, apperror.Validation, "Invalid credentials")
		})
	}
	assertRegistrationCounts(t, 0)
}

func TestLoginWithPasswordRejectsInvalidJSON(t *testing.T) {
	testutil.ResetDB(t, testDB)
	mux := newTestRouter()

	for _, tc := range []struct {
		name string
		body string
	}{
		{"empty body", ""},
		{"malformed JSON", `{"email":`},
		{"wrong email type", `{"email":42,"password":"TestPassword123!"}`},
		{"wrong password type", `{"email":"testemail@gmail.com","password":42}`},
		{"array instead of object", `[]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := loginWithRawBody(t, mux, tc.body)
			assertLoginError(t, rec, http.StatusBadRequest, apperror.Validation, "Invalid JSON body")
		})
	}
	assertRegistrationCounts(t, 0)
}

func TestLoginWithPasswordSetsSecureCookie(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, true)
	createLoginTestUser(t, mux)

	rec := loginWithPassword(t, mux, map[string]any{
		"email":    loginTestEmail,
		"password": loginTestPassword,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	cookie := loginSessionCookie(t, rec)
	require.True(t, cookie.Secure)
	require.True(t, cookie.HttpOnly)
	assertLoginSessionCount(t, redisClient, 1)
}

func TestLoginWithPasswordCreatesSeparateSessions(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	createLoginTestUser(t, mux)
	body := map[string]any{"email": loginTestEmail, "password": loginTestPassword}

	first := loginWithPassword(t, mux, body)
	require.Equal(t, http.StatusOK, first.Code, first.Body.String())
	firstCookie := loginSessionCookie(t, first)

	second := loginWithPassword(t, mux, body)
	require.Equal(t, http.StatusOK, second.Code, second.Body.String())
	secondCookie := loginSessionCookie(t, second)

	require.NotEqual(t, firstCookie.Value, secondCookie.Value)
	assertLoginSessionCount(t, redisClient, 2)
}

func TestLoginWithPasswordFailsOnInvalidStoredHash(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	registered := createLoginTestUser(t, mux)
	_, err := testDB.Exec(context.Background(),
		"UPDATE user_credentials SET password_hash = $1 WHERE user_id = $2", "invalid-hash", registered.ID)
	require.NoError(t, err)

	rec := loginWithPassword(t, mux, map[string]any{
		"email":    loginTestEmail,
		"password": loginTestPassword,
	})
	assertLoginError(t, rec, http.StatusInternalServerError, apperror.Internal, "Internal server error")
	assertLoginSessionCount(t, redisClient, 0)
}

func TestLoginWithPasswordFailsWhenUserLookupFails(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	createLoginTestUser(t, mux)
	ctx := context.Background()

	// Make the credentials query fail without closing the shared test database.
	_, err := testDB.Exec(ctx, "ALTER TABLE user_credentials RENAME TO login_test_credentials")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := testDB.Exec(ctx, "ALTER TABLE login_test_credentials RENAME TO user_credentials")
		require.NoError(t, err)
	})

	rec := loginWithPassword(t, mux, map[string]any{
		"email":    loginTestEmail,
		"password": loginTestPassword,
	})
	assertLoginError(t, rec, http.StatusInternalServerError, apperror.Internal, "Internal server error")
	assertLoginSessionCount(t, redisClient, 0)
}

func TestLoginWithPasswordFailsWhenSessionCannotBeSaved(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	createLoginTestUser(t, mux)

	// Keep Redis reachable but deny the SET command used to store sessions.
	err := redisClient.Do(context.Background(), "ACL", "SETUSER", "default", "-set").Err()
	require.NoError(t, err)

	rec := loginWithPassword(t, mux, map[string]any{
		"email":    loginTestEmail,
		"password": loginTestPassword,
	})
	assertLoginError(t, rec, http.StatusInternalServerError, apperror.Internal, "Internal server error")
	assertLoginSessionCount(t, redisClient, 0)
}

func newLoginTestRouter(t *testing.T, secureCookies bool) (*http.ServeMux, *goredis.Client) {
	t.Helper()

	t.Setenv("GITHUB_CLIENT_ID", "test-client")
	t.Setenv("GITHUB_CLIENT_SECRET", "test-secret")
	t.Setenv("GITHUB_REDIRECT_URI", "http://localhost/auth/github/callback")

	testutil.ResetDB(t, testDB)
	redisClient := testutil.StartRedis(t)
	mux := http.NewServeMux()

	app.RegisterRoutes(mux, testDB, redisClient, secureCookies)
	return mux, redisClient
}

func createLoginTestUser(t *testing.T, mux http.Handler) user.RegisterResponse {
	t.Helper()

	rec := registerUserWithPassword(t, mux, map[string]any{
		"email":    loginTestEmail,
		"password": loginTestPassword,
	})
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var response user.RegisterResponse

	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	return response
}

func loginWithPassword(t *testing.T, mux http.Handler, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()

	data, err := json.Marshal(body)
	require.NoError(t, err)

	return loginWithRawBody(t, mux, string(data))
}

func loginWithRawBody(t *testing.T, mux http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func loginSessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()

	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	cookie := cookies[0]
	require.Equal(t, "trest_session", cookie.Name)
	require.NotEmpty(t, cookie.Value)
	return cookie
}

func assertLoginError(t *testing.T, rec *httptest.ResponseRecorder, status int, code apperror.Code, message string) {
	t.Helper()

	require.Equal(t, status, rec.Code, rec.Body.String())
	var response httpx.ErrorResponse

	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, string(code), response.Error.Code)
	require.Equal(t, message, response.Error.Message)
	require.Empty(t, rec.Result().Cookies())
}

func assertLoginSessionCount(t *testing.T, client *goredis.Client, want int64) {
	t.Helper()

	count, err := client.DBSize(context.Background()).Result()
	require.NoError(t, err)
	require.Equal(t, want, count)
}
