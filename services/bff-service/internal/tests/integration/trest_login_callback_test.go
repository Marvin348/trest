package integration

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/Marvin348/bff-service/internal/session"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestTrestCallback(t *testing.T) {
	server := mockAuthServer(t)
	mux, redisClient := newLoginTestRouter(t, true, server.URL+"/oauth/token")
	state, bindingCookie := prepareTrestCallback(t, mux)

	query := url.Values{
		"code":  {"test-code"},
		"state": {state},
	}

	req := httptest.NewRequest(
		http.MethodGet,
		"/auth/trest/callback?"+query.Encode(),
		nil,
	)

	req.AddCookie(bindingCookie)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	var sessionCookie, deletedBinding *http.Cookie
	for _, cookie := range rec.Result().Cookies() {
		switch cookie.Name {
		case "trest_bff_session":
			sessionCookie = cookie
		case "trest_bff_oauth_binding":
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

	ctx := context.Background()

	sessionKey := fmt.Sprintf("bff:session:%x", sha256.Sum256([]byte(sessionCookie.Value)))
	rawSession, err := redisClient.Get(ctx, sessionKey).Bytes()
	require.NoError(t, err)

	var savedSession session.Session
	require.NoError(t, json.Unmarshal(rawSession, &savedSession))
	require.WithinDuration(t, savedSession.ExpiresAt, sessionCookie.Expires, time.Second)

	ttl, err := redisClient.TTL(ctx, sessionKey).Result()
	require.NoError(t, err)
	require.Positive(t, ttl)

	flowKey := fmt.Sprintf("oauth:trest:%x", sha256.Sum256([]byte(state)))
	exists, err := redisClient.Exists(ctx, flowKey).Result()
	require.NoError(t, err)
	require.Zero(t, exists, "OAuth bff flow must be consumed after the callback")
}

func TestTrestCallbackRejectsMissingParameters(t *testing.T) {
	server := unexpectedTokenExchange(t)
	mux, redisClient := newLoginTestRouter(t, true, server.URL+"/oauth/token")
	state, binding := prepareTrestCallback(t, mux)

	for _, tc := range []struct {
		name  string
		code  string
		state string
	}{
		{"missing code", "", state},
		{"missing state", "test-code", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := completeTrestCallback(t, mux, tc.code, tc.state, binding)
			assertTrestCallbackError(t, rec, http.StatusBadRequest, apperror.Validation, "Invalid OAuth callback")
		})
	}
	assertBFFSessionCount(t, redisClient, 0)
}

func TestTrestCallbackRejectsInvalidBinding(t *testing.T) {
	server := unexpectedTokenExchange(t)
	mux, redisClient := newLoginTestRouter(t, true, server.URL+"/oauth/token")

	for _, tc := range []struct {
		name    string
		cookie  *http.Cookie
		message string
	}{
		{"missing cookie", nil, "Invalid OAuth browser binding"},
		{"empty cookie", &http.Cookie{Name: "trest_bff_oauth_binding"}, "Invalid OAuth browser binding"},
		{"wrong binding", &http.Cookie{Name: "trest_bff_oauth_binding", Value: "wrong-binding"}, "Invalid or expired OAuth state"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state, _ := prepareTrestCallback(t, mux)
			rec := completeTrestCallback(t, mux, "test-code", state, tc.cookie)
			assertTrestCallbackError(t, rec, http.StatusBadRequest, apperror.Validation, tc.message)
		})
	}
	assertBFFSessionCount(t, redisClient, 0)
}

func TestTrestCallbackRejectsInvalidState(t *testing.T) {
	server := unexpectedTokenExchange(t)
	mux, redisClient := newLoginTestRouter(t, true, server.URL+"/oauth/token")
	state, binding := prepareTrestCallback(t, mux)

	flowKey := fmt.Sprintf("oauth:trest:%x", sha256.Sum256([]byte(state)))
	expired, err := redisClient.Expire(t.Context(), flowKey, -time.Second).Result()
	require.NoError(t, err)
	require.True(t, expired)

	for _, tc := range []struct{ name, state string }{
		{"unknown state", "unknown-state"},
		{"expired state", state},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := completeTrestCallback(t, mux, "test-code", tc.state, binding)
			assertTrestCallbackError(t, rec, http.StatusBadRequest, apperror.Validation, "Invalid or expired OAuth state")
		})
	}
	assertBFFSessionCount(t, redisClient, 0)
}

func TestTrestCallbackRejectsReplay(t *testing.T) {
	server := mockAuthServer(t)
	mux, redisClient := newLoginTestRouter(t, true, server.URL+"/oauth/token")
	state, binding := prepareTrestCallback(t, mux)

	rec := completeTrestCallback(t, mux, "test-code", state, binding)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	replay := completeTrestCallback(t, mux, "test-code", state, binding)
	assertTrestCallbackError(t, replay, http.StatusBadRequest, apperror.Validation, "Invalid or expired OAuth state")
	assertBFFSessionCount(t, redisClient, 1)
}

func TestTrestCallbackRejectsTokenExchangeFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"code rejected", http.StatusBadRequest, `{"error":"invalid_grant"}`},
		{"invalid response", http.StatusOK, `invalid-json`},
		{"missing access token", http.StatusOK, `{"token_type":"Bearer"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := newAuthTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				if _, err := io.WriteString(w, tc.body); err != nil {
					t.Error(err)
				}
			}, nil)
			mux, redisClient := newLoginTestRouter(t, true, server.URL+"/oauth/token")
			state, binding := prepareTrestCallback(t, mux)

			rec := completeTrestCallback(t, mux, "test-code", state, binding)
			assertTrestCallbackError(t, rec, http.StatusBadRequest, apperror.Validation, "OAuth code exchange failed")
			assertBFFSessionCount(t, redisClient, 0)
			assertTrestFlowConsumed(t, redisClient, state)
		})
	}
}

func TestTrestCallbackFailsWhenSessionCannotBeSaved(t *testing.T) {
	server := mockAuthServer(t)
	mux, redisClient := newLoginTestRouter(t, true, server.URL+"/oauth/token")
	state, binding := prepareTrestCallback(t, mux)
	err := redisClient.Do(t.Context(), "ACL", "SETUSER", "default", "-set").Err()
	require.NoError(t, err)

	rec := completeTrestCallback(t, mux, "test-code", state, binding)
	assertTrestCallbackError(t, rec, http.StatusInternalServerError, apperror.Internal, "Internal server error")
	assertBFFSessionCount(t, redisClient, 0)
	assertTrestFlowConsumed(t, redisClient, state)
}

func completeTrestCallback(t *testing.T, mux http.Handler, code, state string, binding *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	query := url.Values{"code": {code}, "state": {state}}
	req := httptest.NewRequest(http.MethodGet, "/auth/trest/callback?"+query.Encode(), nil)
	if binding != nil {
		req.AddCookie(binding)
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	return rec
}

func unexpectedTokenExchange(t *testing.T) *httptest.Server {
	t.Helper()
	
	return newAuthTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("invalid callback must be rejected before the token exchange")
		w.WriteHeader(http.StatusInternalServerError)
	}, nil)
}

func assertTrestCallbackError(t *testing.T, rec *httptest.ResponseRecorder, status int, code apperror.Code, message string) {
	t.Helper()
	require.Equal(t, status, rec.Code, rec.Body.String())

	var response httpx.ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, string(code), response.Error.Code)
	require.Equal(t, message, response.Error.Message)
	require.Empty(t, rec.Result().Cookies())
	require.Empty(t, rec.Header().Get("Location"))
}

func assertBFFSessionCount(t *testing.T, redisClient *redis.Client, count int) {
	t.Helper()
	keys, err := redisClient.Keys(t.Context(), "bff:session:*").Result()
	require.NoError(t, err)
	require.Len(t, keys, count)
}

func assertTrestFlowConsumed(t *testing.T, redisClient *redis.Client, state string) {
	t.Helper()
	key := fmt.Sprintf("oauth:trest:%x", sha256.Sum256([]byte(state)))
	exists, err := redisClient.Exists(t.Context(), key).Result()
	require.NoError(t, err)
	require.Zero(t, exists)
}
