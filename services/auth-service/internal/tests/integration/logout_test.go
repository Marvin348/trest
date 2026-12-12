package integration

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
	"github.com/stretchr/testify/require"
)

func TestLogoutDeletesSessionAndCookie(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, true)
	cookie := loginForLogout(t, mux)

	rec := logoutWithCookie(t, mux, cookie)
	assertLoggedOut(t, rec, true)
	assertLoginSessionCount(t, redisClient, 0)

	// Retrying with the old cookie still succeeds.
	retry := logoutWithCookie(t, mux, cookie)
	assertLoggedOut(t, retry, true)
	assertLoginSessionCount(t, redisClient, 0)
}

func TestLogoutWithoutActiveSession(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	for _, tc := range []struct {
		name   string
		cookie *http.Cookie
	}{
		{"missing cookie", nil},
		{"empty cookie", &http.Cookie{Name: "trest_session"}},
		{"unknown session", &http.Cookie{Name: "trest_session", Value: "expired-session"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := logoutWithCookie(t, mux, tc.cookie)
			assertLoggedOut(t, rec, false)
			assertLoginSessionCount(t, redisClient, 0)
		})
	}
}

func TestLogoutKeepsOtherSessions(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	firstCookie := loginForLogout(t, mux)
	secondLogin := loginWithPassword(t, mux, map[string]any{
		"email":    loginTestEmail,
		"password": loginTestPassword,
	})
	require.Equal(t, http.StatusOK, secondLogin.Code, secondLogin.Body.String())
	secondCookie := loginSessionCookie(t, secondLogin)

	rec := logoutWithCookie(t, mux, firstCookie)
	assertLoggedOut(t, rec, false)
	assertLoginSessionCount(t, redisClient, 1)

	secondKey := fmt.Sprintf("session:%x", sha256.Sum256([]byte(secondCookie.Value)))
	exists, err := redisClient.Exists(context.Background(), secondKey).Result()
	require.NoError(t, err)
	require.EqualValues(t, 1, exists)
}

func TestLogoutFailsWhenSessionCannotBeDeleted(t *testing.T) {
	mux, redisClient := newLoginTestRouter(t, false)
	cookie := loginForLogout(t, mux)

	err := redisClient.Do(context.Background(), "ACL", "SETUSER", "default", "-del").Err()
	require.NoError(t, err)

	rec := logoutWithCookie(t, mux, cookie)
	require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
	var response httpx.ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, string(apperror.Internal), response.Error.Code)
	require.Equal(t, "Failed to log out", response.Error.Message)
	// Keep the cookie so the client can retry server-side revocation.
	require.Empty(t, rec.Result().Cookies())
	assertLoginSessionCount(t, redisClient, 1)
}

func loginForLogout(t *testing.T, mux http.Handler) *http.Cookie {
	t.Helper()
	createLoginTestUser(t, mux)
	rec := loginWithPassword(t, mux, map[string]any{
		"email":    loginTestEmail,
		"password": loginTestPassword,
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return loginSessionCookie(t, rec)
}

func logoutWithCookie(t *testing.T, mux http.Handler, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func assertLoggedOut(t *testing.T, rec *httptest.ResponseRecorder, secureCookies bool) {
	t.Helper()
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	require.Empty(t, rec.Body.String())
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	cookie := cookies[0]
	require.Equal(t, "trest_session", cookie.Name)
	require.Empty(t, cookie.Value)
	require.Equal(t, -1, cookie.MaxAge)
	require.True(t, cookie.Expires.Before(time.Now()))
	require.Equal(t, "/", cookie.Path)
	require.True(t, cookie.HttpOnly)
	require.Equal(t, secureCookies, cookie.Secure)
	require.Equal(t, http.SameSiteLaxMode, cookie.SameSite)
}
