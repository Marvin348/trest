package integration

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/Marvin348/auth-service/internal/authorization"
	"github.com/Marvin348/auth-service/internal/session"
	"github.com/Marvin348/auth-service/internal/transport"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/stretchr/testify/require"
)

func TestResumeAuthorization(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, true)
	client := createOAuthClient(t)
	flow := startAuthorization(t, router, client, nil)
	user := createLoginTestUser(t, router)
	sessionCookie := createAuthenticatedSession(t, redisClient, user.ID)

	rec := resumeAuthorization(t, router, flow.ID, sessionCookie, flow.BindingCookie)
	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
	require.Equal(t, "/oauth/authorize?"+authorizationQuery(client, flow.CodeVerifier).Encode(),
		rec.Header().Get("Location"))

	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	deletedBinding := cookies[0]
	require.Equal(t, flow.BindingCookie.Name, deletedBinding.Name)
	require.Equal(t, flow.BindingCookie.Path, deletedBinding.Path)
	require.Equal(t, flow.BindingCookie.Secure, deletedBinding.Secure)
	require.Equal(t, -1, deletedBinding.MaxAge)
	require.Empty(t, deletedBinding.Value)

	_, err := authorization.NewPendingRepository(redisClient).Get(t.Context(), flow.ID)
	require.ErrorIs(t, err, authorization.ErrInvalidPendingAuthorization)
	assertLoginSessionCount(t, redisClient, 1)

	replay := resumeAuthorization(t, router, flow.ID, sessionCookie, flow.BindingCookie)
	assertLoginError(t, replay, http.StatusBadRequest, apperror.Validation, "Invalid or expired flow")
}

func TestResumeRequiresFlowID(t *testing.T) {
	rec := resumeAuthorization(t, newTestRouter(), "")
	assertLoginError(t, rec, http.StatusBadRequest, apperror.Validation, "Missing flow ID")
}

func TestResumeRequiresValidSession(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	flowID := createPendingLogin(t, redisClient)

	pendingRepo := authorization.NewPendingRepository(redisClient)
	pending, err := pendingRepo.Get(t.Context(), flowID)
	require.NoError(t, err)

	binding := &http.Cookie{Name: "trest_pending_binding", Value: pending.BrowserBinding}

	// The Redis entry still exists; only the session itself has expired.
	err = session.NewRepository(redisClient).Save(t.Context(), "expired-session",
		session.Session{ExpiresAt: time.Now().Add(-time.Minute)}, time.Minute)
	require.NoError(t, err)

	for _, tc := range []struct {
		name   string
		cookie *http.Cookie
	}{
		{"missing session", nil},
		{"unknown session", &http.Cookie{Name: transport.SessionCookieName, Value: "unknown-session"}},
		{"expired session", &http.Cookie{Name: transport.SessionCookieName, Value: "expired-session"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := resumeAuthorization(t, router, flowID, tc.cookie, binding)
			assertLoginError(t, rec, http.StatusUnauthorized, apperror.Unauthorized, "Login required")
			_, err := pendingRepo.Get(t.Context(), flowID)
			require.NoError(t, err, "failed login checks must keep the pending authorization")
		})
	}
}

func TestResumeRejectsInvalidPendingAuthorization(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client := createOAuthClient(t)

	user := createLoginTestUser(t, router)
	sessionCookie := createAuthenticatedSession(t, redisClient, user.ID)

	login := startAuthorization(t, router, client, nil)

	consent := startAuthorization(t, router, client, sessionCookie)

	expired := startAuthorization(t, router, client, nil)

	key := fmt.Sprintf("oauth:pending:%x", sha256.Sum256([]byte(expired.ID)))

	removed, err := redisClient.Expire(t.Context(), key, -time.Second).Result()
	require.NoError(t, err)
	require.True(t, removed, "expire the pending flow immediately")

	wrongBinding := &http.Cookie{Name: login.BindingCookie.Name, Value: "wrong-binding"}

	for _, tc := range []struct {
		name    string
		flowID  string
		binding *http.Cookie
		message string
	}{
		{"missing binding", login.ID, nil, "Missing browser binding"},
		{"wrong binding", login.ID, wrongBinding, "Invalid or expired flow"},
		{"unknown flow", "unknown-flow", login.BindingCookie, "Invalid or expired flow"},
		{"expired flow", expired.ID, expired.BindingCookie, "Invalid or expired flow"},
		{"consent pending", consent.ID, consent.BindingCookie, "Invalid or expired flow"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := resumeAuthorization(t, router, tc.flowID, sessionCookie, tc.binding)
			assertLoginError(t, rec, http.StatusBadRequest, apperror.Validation, tc.message)
		})
	}

	pendingRepo := authorization.NewPendingRepository(redisClient)
	_, err = pendingRepo.Get(t.Context(), login.ID)
	require.NoError(t, err, "wrong binding must not consume the login flow")

	_, err = pendingRepo.Get(t.Context(), consent.ID)
	require.NoError(t, err, "resume must not consume a consent flow")
}

func resumeAuthorization(t *testing.T, router http.Handler,
	flowID string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	target := "/oauth/resume"
	if flowID != "" {
		target += "?flow_id=" + url.QueryEscape(flowID)
	}
	req := httptest.NewRequest(http.MethodGet, target, nil)
	for _, cookie := range cookies {
		if cookie != nil {
			req.AddCookie(cookie)
		}
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}
