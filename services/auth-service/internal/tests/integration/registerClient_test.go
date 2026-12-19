package integration

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Marvin348/internal/app"
	"github.com/Marvin348/internal/authorization"
	"github.com/Marvin348/internal/tests/testutil"
	"github.com/Marvin348/internal/transport"
	"github.com/Marvin348/trest/packages/platform/httpx"
	"github.com/stretchr/testify/require"
)

const testClientAdminToken = "test-client-registration-token"

func TestRegisterPublicClient(t *testing.T) {
	router := newRegisterClientTestRouter(t)
	body := registerClientBody(true, []string{"projects:read", "projects:write"})

	rec := registerClient(t, router, testClientAdminToken, body)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

	var response authorization.RegisterClientResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.NotEmpty(t, response.ClientID)
	require.Equal(t, body["name"], response.Name)
	require.True(t, response.IsPublic)
	require.Nil(t, response.ClientSecret)
	require.Equal(t, body["redirect_uris"], response.RedirectURIs)
	require.Equal(t, body["scopes"], response.Scopes)
	require.Equal(t, []string{"authorization_code", "refresh_token"}, response.GrantTypes)
	require.Equal(t, []string{"code"}, response.ResponseTypes)
	require.False(t, response.CreatedAt.IsZero())

	saved, err := authorization.NewRepository(testDB).GetByID(t.Context(), response.ClientID)
	require.NoError(t, err)
	require.Equal(t, response.Name, saved.Name)
	require.True(t, saved.IsPublic)
	require.Nil(t, saved.SecretHash)
	require.Equal(t, response.RedirectURIs, saved.RedirectURIs)
	require.Equal(t, response.Scopes, saved.Scopes)
}

func TestRegisterConfidentialClient(t *testing.T) {
	router := newRegisterClientTestRouter(t)
	body := registerClientBody(false, []string{"projects:read", "projects:write"})

	rec := registerClient(t, router, testClientAdminToken, body)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

	var response authorization.RegisterClientResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.NotEmpty(t, response.ClientID)
	require.Equal(t, body["name"], response.Name)
	require.False(t, response.IsPublic)
	require.NotEmpty(t, response.ClientSecret)
	require.Equal(t, body["redirect_uris"], response.RedirectURIs)
	require.Equal(t, body["scopes"], response.Scopes)
	require.Equal(t, []string{"authorization_code", "refresh_token"}, response.GrantTypes)
	require.Equal(t, []string{"code"}, response.ResponseTypes)
	require.False(t, response.CreatedAt.IsZero())

	saved, err := authorization.NewRepository(testDB).GetByID(t.Context(), response.ClientID)
	require.NoError(t, err)
	require.Equal(t, response.Name, saved.Name)
	require.False(t, saved.IsPublic)
	require.NotNil(t, saved.SecretHash)
	require.Equal(t, response.RedirectURIs, saved.RedirectURIs)
	require.Equal(t, response.Scopes, saved.Scopes)
}

func TestRegisterClietInvalidScopes(t *testing.T) {
	router := newRegisterClientTestRouter(t)
	body := registerClientBody(false, []string{"wrong-scope:read"})

	rec := registerClient(t, router, testClientAdminToken, body)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())

	var count int
	err := testDB.QueryRow(t.Context(), "SELECT COUNT(*) FROM oauth_clients").Scan(&count)
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestRegisterClientWrongAdminToken(t *testing.T) {
	router := newRegisterClientTestRouter(t)
	body := registerClientBody(false, []string{"projects:read"})

	rec := registerClient(t, router, "wrong-token", body)
	require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "invalid or missing admin registration token")

	var count int
	err := testDB.QueryRow(t.Context(), "SELECT COUNT(*) FROM oauth_clients").Scan(&count)
	require.NoError(t, err)
	require.Zero(t, count)
}

func TestRegisterClientInvalidBody(t *testing.T) {
	router := newRegisterClientTestRouter(t)
	body := registerClientBody(false, []string{"projects:read"})
	body["is_public"] = "false"

	rec := registerClient(t, router, testClientAdminToken, body)
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())

	var response httpx.ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, "VALIDATION_ERROR", response.Error.Code)
	require.Equal(t, "Invalid JSON body", response.Error.Message)
}

func newRegisterClientTestRouter(t *testing.T) http.Handler {
	t.Helper()

	testutil.ResetDB(t, testDB)
	mux := http.NewServeMux()
	app.RegisterRoutes(mux, testDB, nil, false, []byte(testOAuthGlobalSecret), testClientAdminToken)
	return transport.CSRF(mux)
}

func registerClientBody(isPublic bool, scopes []string) map[string]any {
	return map[string]any{
		"name":          "Test OAuth Client",
		"is_public":     isPublic,
		"redirect_uris": []string{"https://client.example/callback"},
		"scopes":        scopes,
	}
}

func registerClient(t *testing.T, router http.Handler, adminToken string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()

	data, err := json.Marshal(body)
	require.NoError(t, err)
	req := httptest.NewRequest(http.MethodPost, "/admin/oauth/clients", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	if adminToken != "" {
		req.Header.Set("Authorization", "Bearer "+adminToken)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}
