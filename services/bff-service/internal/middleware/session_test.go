package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Marvin348/bff-service/internal/session"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
	"github.com/stretchr/testify/require"
)

type fakeSessionService struct {
	accessToken string
	err         error
	sessionID   string
	calls       int
}

func (f *fakeSessionService) GetAccessToken(
	ctx context.Context,
	sessionID string,
) (string, error) {
	f.sessionID = sessionID
	f.calls++
	return f.accessToken, f.err
}

func TestRequireSession(t *testing.T) {
	service := &fakeSessionService{
		accessToken: "test-access-token",
	}

	req := httptest.NewRequest(http.MethodPost, "/projects", nil)
	req.Header.Set("Authorization", "Bearer client-supplied-token")
	req.AddCookie(&http.Cookie{
		Name:  "trest_bff_session",
		Value: "test-session-id",
	})

	rec := httptest.NewRecorder()

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "Bearer test-access-token",
			r.Header.Get("Authorization"))

		w.WriteHeader(http.StatusOK)
	})

	handler := RequireSession(service)(next)
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "test-session-id", service.sessionID)
	require.Equal(t, 1, service.calls)
}

func TestRequireSessionRejectsMissingCookie(t *testing.T) {
	for _, tc := range []struct {
		name   string
		cookie *http.Cookie
	}{
		{"missing cookie", nil},
		{"empty cookie", &http.Cookie{Name: "trest_bff_session"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &fakeSessionService{accessToken: "test-access-token"}
			rec := requestSessionError(t, service, tc.cookie)
			assertSessionErrorResponse(t, rec, http.StatusUnauthorized, apperror.Unauthorized, "Authentication required")
			require.Zero(t, service.calls)
		})
	}
}

func TestRequireSessionRejectsInvalidSession(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"session not found", session.ErrSessionNotFound},
		{"session expired", session.ErrSessionExpired},
		{"access token expired", session.ErrAccessTokenExpired},
		{"wrapped session error", fmt.Errorf("get session: %w", session.ErrSessionNotFound)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service := &fakeSessionService{err: tc.err}
			cookie := &http.Cookie{Name: "trest_bff_session", Value: "test-session-id"}
			rec := requestSessionError(t, service, cookie)
			assertSessionErrorResponse(t, rec, http.StatusUnauthorized, apperror.Unauthorized, "Authentication required")
			require.Equal(t, "test-session-id", service.sessionID)
			require.Equal(t, 1, service.calls)
		})
	}
}

func TestRequireSessionHandlesUnexpectedError(t *testing.T) {
	service := &fakeSessionService{err: errors.New("redis connection failed")}
	cookie := &http.Cookie{Name: "trest_bff_session", Value: "test-session-id"}

	rec := requestSessionError(t, service, cookie)
	assertSessionErrorResponse(t, rec, http.StatusInternalServerError, apperror.Internal, "Internal server error")
	require.Equal(t, 1, service.calls)
}

func TestRequireSessionPreservesAppError(t *testing.T) {
	service := &fakeSessionService{err: &apperror.AppError{
		Code:    apperror.Unavailable,
		Message: "Session storage unavailable",
	}}
	cookie := &http.Cookie{Name: "trest_bff_session", Value: "test-session-id"}

	rec := requestSessionError(t, service, cookie)
	assertSessionErrorResponse(t, rec, http.StatusServiceUnavailable, apperror.Unavailable, "Session storage unavailable")
	require.Equal(t, 1, service.calls)
}

func requestSessionError(t *testing.T, service AccessTokenProvider, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/projects", nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("next handler must not be called when session validation fails")
	})
	
	rec := httptest.NewRecorder()
	RequireSession(service)(next).ServeHTTP(rec, req)
	return rec
}

func assertSessionErrorResponse(t *testing.T, rec *httptest.ResponseRecorder, status int, code apperror.Code, message string) {
	t.Helper()

	require.Equal(t, status, rec.Code, rec.Body.String())

	var response httpx.ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, string(code), response.Error.Code)
	require.Equal(t, message, response.Error.Message)
}
