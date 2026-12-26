package integration

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAuthenticatedRequestThroughProxy(t *testing.T) {
	server := mockAuthServer(t)
	projectServer := mockProjectService(t, "test-access-token")
	mux, _ := newBFFTestRouter(t, true, server.URL+"/oauth/token", projectServer.URL)
	state, binding := prepareTrestCallback(t, mux)

	rec := completeTrestCallback(t, mux, "test-code", state, binding)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	sessionCookie := proxySessionCookie(t, rec)

	req := httptest.NewRequest(http.MethodGet, "/projects", nil)
	req.AddCookie(sessionCookie)
	req.Header.Set("Authorization", "Bearer client-supplied-token")

	projectRec := httptest.NewRecorder()
	mux.ServeHTTP(projectRec, req)

	require.Equal(t, http.StatusOK, projectRec.Code)
	require.JSONEq(t, `{"projects":[]}`, projectRec.Body.String())
}

func TestProxyRejectsUnknownSession(t *testing.T) {
	projectServer := newProjectTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("project service must not be called with an unknown session")
		w.WriteHeader(http.StatusInternalServerError)
	})

	mux, _ := newBFFTestRouter(t, true, "", projectServer.URL)
	req := httptest.NewRequest(http.MethodGet, "/projects", nil)
	req.AddCookie(&http.Cookie{Name: "trest_bff_session", Value: "unknown-session"})

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"error":{"code":"Unauthorized","message":"Authentication required"}}`, rec.Body.String())
}

func TestProxyPreservesProjectServiceError(t *testing.T) {
	const body = `{"error":{"code":"FORBIDDEN","message":"Access denied"}}`
	server := mockAuthServer(t)
	projectServer := newProjectTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer test-access-token", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, err := w.Write([]byte(body))
		assert.NoError(t, err)
	})

	mux, _ := newBFFTestRouter(t, true, server.URL+"/oauth/token", projectServer.URL)
	state, binding := prepareTrestCallback(t, mux)
	callback := completeTrestCallback(t, mux, "test-code", state, binding)
	require.Equal(t, http.StatusNoContent, callback.Code, callback.Body.String())

	req := httptest.NewRequest(http.MethodGet, "/projects", nil)
	req.AddCookie(proxySessionCookie(t, callback))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	require.JSONEq(t, body, rec.Body.String())
}

func proxySessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()

	res := rec.Result()
	defer res.Body.Close()

	for _, cookie := range res.Cookies() {
		if cookie.Name == "trest_bff_session" {
			require.NotEmpty(t, cookie.Value)
			return cookie
		}
	}
	t.Fatal("BFF session cookie missing from callback response")
	return nil
}

func mockProjectService(t *testing.T, expectedAccessToken string) *httptest.Server {
	t.Helper()
	
	return newProjectTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer "+expectedAccessToken, r.Header.Get("Authorization"))

		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(`{"projects":[]}`))
		assert.NoError(t, err)
	})
}

func newProjectTestServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()

	mock := http.NewServeMux()
	mock.HandleFunc("GET /projects", handler)
	server := httptest.NewServer(mock)
	t.Cleanup(server.Close)

	return server
}
