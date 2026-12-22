package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"example.com/trest/services/project-service/internal/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testIntrospectionClientID     = "test-client"
	testIntrospectionClientSecret = "test-secret"
)

func TestRequireAuthSetsPrincipalForActiveToken(t *testing.T) {
	const accessToken = "test-access-token"
	const subject = "11111111-1111-4111-8111-111111111111"

	client := newIntrospectionTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/oauth/introspect", r.URL.Path)
		assert.Equal(t, "application/x-www-form-urlencoded", r.Header.Get("Content-Type"))

		clientID, clientSecret, ok := r.BasicAuth()
		assert.True(t, ok)
		assert.Equal(t, testIntrospectionClientID, clientID)
		assert.Equal(t, testIntrospectionClientSecret, clientSecret)
		assert.NoError(t, r.ParseForm())
		assert.Equal(t, accessToken, r.PostForm.Get("token"))

		w.Header().Set("Content-Type", "application/json")
		_, err := io.WriteString(w, `{"active":true,"sub":"`+subject+`","scope":"projects:read deployments:write"}`)
		assert.NoError(t, err)
	})

	handler := RequireAuth(client)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok := auth.PrincipalFromContext(r.Context())
		require.True(t, ok)
		require.Equal(t, uuid.MustParse(subject), principal.UserID)
		require.Equal(t, []string{"projects:read", "deployments:write"}, principal.Scopes)
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := requestWithAuthorization(handler, "Bearer "+accessToken)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
}

func TestRequireAuthInvalidAccessToken(t *testing.T) {
	accessToken := "invalid-access-token"
	const subject = "11111111-1111-4111-8111-111111111111"

	client := newIntrospectionTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/oauth/introspect", r.URL.Path)
		assert.Equal(t, "application/x-www-form-urlencoded", r.Header.Get("Content-Type"))

		clientID, clientSecret, ok := r.BasicAuth()
		assert.True(t, ok)
		assert.Equal(t, testIntrospectionClientID, clientID)
		assert.Equal(t, testIntrospectionClientSecret, clientSecret)
		assert.NoError(t, r.ParseForm())
		assert.Equal(t, accessToken, r.PostForm.Get("token"))

		w.Header().Set("Content-Type", "application/json")
		_, err := io.WriteString(w, `{"active":false,"sub":"`+subject+`","scope":"projects:read deployments:write"}`)
		assert.NoError(t, err)
	})

	handler := RequireAuth(client)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Fail(t, "next handler must not be called when token is inactive")
	}))

	rec := requestWithAuthorization(handler, "Bearer "+accessToken)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Header().Get("WWW-Authenticate"), "Bearer")
}

func TestRequireAuthMissingAccessToken(t *testing.T) {
	client := newIntrospectionTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Fail(t, "introspection endpoint must not be called when Authorization header is missing")
	})

	handler := RequireAuth(client)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Fail(t, "next handler must not be called when Authorization header is missing")
	}))

	rec := requestWithAuthorization(handler, "")

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
}

func TestRequireAuthServiceUnavailable(t *testing.T) {
	accessToken := "some-valid-looking-token"

	client := newIntrospectionTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/oauth/introspect", r.URL.Path)

		w.WriteHeader(http.StatusServiceUnavailable)
	})

	handler := RequireAuth(client)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Fail(t, "next handler must not be called when auth service is unavailable")
	}))

	rec := requestWithAuthorization(handler, "Bearer "+accessToken)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
}

func newIntrospectionTestClient(t *testing.T, handler http.HandlerFunc) *auth.Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	return auth.New(server.URL, testIntrospectionClientID, testIntrospectionClientSecret)
}

func requestWithAuthorization(handler http.Handler, authorization string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/projects", nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}
