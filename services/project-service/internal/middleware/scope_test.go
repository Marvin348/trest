package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"example.com/trest/services/project-service/internal/auth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequireScopeAllowed(t *testing.T) {
	userID := uuid.NewV4()

	principal := auth.Principal{
		UserID: userID,
		Scopes: []string{"projects:read", "projects:write"},
	}

	nextCalled := false
	handler := RequireScope("projects:write", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nextCalled = true
	}))

	req := httptest.NewRequest(http.MethodPost, "/projects", nil)
	ctx := auth.WithPrincipal(req.Context(), principal)
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.True(t, nextCalled, "next handler must be called when required scope is present")
}

func TestRequireScopeMissingScope(t *testing.T) {
	userID := uuid.NewV4()

	principal := auth.Principal{
		UserID: userID,
		Scopes: []string{"projects:read"},
	}

	handler := RequireScope("projects:write", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Fail(t, "next handler must not be called when required scope is missing")
	}))

	req := httptest.NewRequest(http.MethodPost, "/projects", nil)
	ctx := auth.WithPrincipal(req.Context(), principal)
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, `Bearer error="insufficient_scope"`, rec.Header().Get("WWW-Authenticate"))
}

func TestRequireScopeWithoutPrincipal(t *testing.T) {
	handler := RequireScope("projects:write", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Fail(t, "next handler must not be called without principal in context")
	}))

	req := httptest.NewRequest(http.MethodPost, "/projects", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, "Bearer", rec.Header().Get("WWW-Authenticate"))
}