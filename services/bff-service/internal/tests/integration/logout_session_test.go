package integration

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Marvin348/bff-service/internal/session"
	"github.com/stretchr/testify/require"
)

func TestLogoutSession(t *testing.T) {
	revokedTokens := make(chan string, 2)
	server := newAuthTestServer(t,
		// Handler POST /oauth/token
		func(w http.ResponseWriter, r *http.Request) {
			writeTestTokens(t, w, "test-access-token", "test-refresh-token")
		},
		// Handler POST /oauth/revoke
		func(w http.ResponseWriter, r *http.Request) {
			revokedTokens <- r.PostFormValue("token")
			w.WriteHeader(http.StatusOK)
		})

	mux, redisClient := newLoginTestRouter(t, true, server.URL+"/oauth/token")
	state, binding := prepareTrestCallback(t, mux)

	callback := completeTrestCallback(t, mux, "test-code", state, binding)
	require.Equal(t, http.StatusNoContent, callback.Code, callback.Body.String())
	sessionCookie := proxySessionCookie(t, callback)

	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.AddCookie(sessionCookie)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	require.Len(t, revokedTokens, 2)
	require.ElementsMatch(t,
		[]string{"test-access-token", "test-refresh-token"},
		[]string{<-revokedTokens, <-revokedTokens},
	)

	_, err := session.NewRepository(redisClient).GetByID(t.Context(), sessionCookie.Value)
	require.ErrorIs(t, err, session.ErrSessionNotFound)
	assertSessionCookieCleared(t, rec)
}

func TestLogoutSessionRequiresAuthentication(t *testing.T) {
	unexpectedAuthRequest := func(w http.ResponseWriter, r *http.Request) {
		t.Error("auth service must not be called without a session")
		w.WriteHeader(http.StatusInternalServerError)
	} 
	server := newAuthTestServer(t, unexpectedAuthRequest, unexpectedAuthRequest)
	mux, _ := newLoginTestRouter(t, true, server.URL+"/oauth/token")
	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"error":{"code":"Unauthorized","message":"Authentication required"}}`, rec.Body.String())
}

func TestLogoutSessionClearsSessionWhenRevocationFails(t *testing.T) {
	revokedTokens := make(chan string, 2)
	server := newAuthTestServer(t,
		func(w http.ResponseWriter, r *http.Request) {
			writeTestTokens(t, w, "test-access-token", "test-refresh-token")
		},
		func(w http.ResponseWriter, r *http.Request) {
			revokedTokens <- r.PostFormValue("token")
			if r.PostFormValue("token_type_hint") == "refresh_token" {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusOK)
		})

	mux, redisClient := newLoginTestRouter(t, true, server.URL+"/oauth/token")
	state, binding := prepareTrestCallback(t, mux)
	callback := completeTrestCallback(t, mux, "test-code", state, binding)
	require.Equal(t, http.StatusNoContent, callback.Code, callback.Body.String())

	sessionCookie := proxySessionCookie(t, callback)

	req := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	req.AddCookie(sessionCookie)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"error":{"code":"INTERNAL_ERROR","message":"Internal server error"}}`, rec.Body.String())
	require.Len(t, revokedTokens, 2)
	require.ElementsMatch(t,
		[]string{"test-access-token", "test-refresh-token"},
		[]string{<-revokedTokens, <-revokedTokens},
	)
	_, err := session.NewRepository(redisClient).GetByID(t.Context(), sessionCookie.Value)
	require.ErrorIs(t, err, session.ErrSessionNotFound)
	assertSessionCookieCleared(t, rec)
}

func assertSessionCookieCleared(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	res := rec.Result()
	defer res.Body.Close()

	cookies := res.Cookies()
	require.Len(t, cookies, 1)
	require.Equal(t, "trest_bff_session", cookies[0].Name)
	require.Empty(t, cookies[0].Value)
	require.Equal(t, -1, cookies[0].MaxAge)
	require.Equal(t, "/", cookies[0].Path)
	require.True(t, cookies[0].HttpOnly)
	require.True(t, cookies[0].Secure)
	require.Equal(t, http.SameSiteLaxMode, cookies[0].SameSite)
}
