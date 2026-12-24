package integration

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Marvin348/auth-service/internal/app"
	"github.com/Marvin348/auth-service/internal/authorization"
	"github.com/Marvin348/auth-service/internal/tests/testutil"
	"github.com/Marvin348/auth-service/internal/transport"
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
	require.Equal(t, "oauth", response.ClientType)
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
	require.Equal(t, "oauth", response.ClientType)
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

func TestRegisterIntrospectionClient(t *testing.T) {
	router := newRegisterClientTestRouter(t)

	rec := registerClient(t, router, testClientAdminToken, introspectionClientBody())
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	var response authorization.RegisterClientResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.NotEmpty(t, response.ClientID)
	require.Equal(t, "introspection", response.ClientType)
	require.False(t, response.IsPublic)
	require.NotEmpty(t, response.ClientSecret)
	require.Empty(t, response.Scopes)
	require.Empty(t, response.RedirectURIs)
	require.Empty(t, response.GrantTypes)
	require.Empty(t, response.ResponseTypes)

	saved, err := authorization.NewRepository(testDB).GetByID(t.Context(), response.ClientID)
	require.NoError(t, err)
	require.Equal(t, "introspection", saved.ClientType)
	require.NotNil(t, saved.SecretHash)
}

func TestRegisterIntrospectionClientRejectsInvalidFields(t *testing.T) {
	for _, tc := range []struct {
		field   string
		value   any
		message string
	}{
		{"is_public", true, "Introspection clients must be confidential"},
		{"scopes", []string{"projects:read"}, "Introspection clients cannot have scopes or redirect URIs"},
		{"redirect_uris", []string{"https://client.example/callback"}, "Introspection clients cannot have scopes or redirect URIs"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			router := newRegisterClientTestRouter(t)
			body := introspectionClientBody()
			body[tc.field] = tc.value

			rec := registerClient(t, router, testClientAdminToken, body)
			assertRegisterClientValidationError(t, rec, tc.message)
		})
	}
}

func TestRegisterClientRejectsMissingFields(t *testing.T) {
	for _, tc := range []struct {
		field   string
		message string
	}{
		{"is_public", "register client failed"},
		{"scopes", "OAuth clients require at least one scope"},
		{"redirect_uris", "OAuth clients require at least one redirect URI"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			router := newRegisterClientTestRouter(t)
			body := registerClientBody(false, []string{"projects:read"})
			delete(body, tc.field)

			rec := registerClient(t, router, testClientAdminToken, body)
			assertRegisterClientValidationError(t, rec, tc.message)
		})
	}
}

func TestRegisterClientInvalidScopes(t *testing.T) {
	router := newRegisterClientTestRouter(t)
	body := registerClientBody(false, []string{"wrong-scope:read"})

	rec := registerClient(t, router, testClientAdminToken, body)
	assertRegisterClientValidationError(t, rec, "register client failed")
}

func TestRegisterClientWrongAdminToken(t *testing.T) {
	router := newRegisterClientTestRouter(t)
	body := registerClientBody(false, []string{"projects:read"})

	rec := registerClient(t, router, "wrong-token", body)
	require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "invalid or missing admin registration token")
	assertNoRegisteredClients(t)
}

func TestRegisterClientInvalidBody(t *testing.T) {
	router := newRegisterClientTestRouter(t)
	body := registerClientBody(false, []string{"projects:read"})
	body["is_public"] = "false"

	rec := registerClient(t, router, testClientAdminToken, body)
	assertRegisterClientValidationError(t, rec, "Invalid JSON body")
}

func assertRegisterClientValidationError(t *testing.T, rec *httptest.ResponseRecorder, message string) {
	t.Helper()

	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())

	var response httpx.ErrorResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
	require.Equal(t, "VALIDATION_ERROR", response.Error.Code)
	require.Equal(t, message, response.Error.Message)
	assertNoRegisteredClients(t)
}

func assertNoRegisteredClients(t *testing.T) {
	t.Helper()

	var count int
	err := testDB.QueryRow(t.Context(), "SELECT COUNT(*) FROM oauth_clients").Scan(&count)
	require.NoError(t, err)
	require.Zero(t, count)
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
		"client_type":   "oauth",
		"is_public":     isPublic,
		"redirect_uris": []string{"https://client.example/callback"},
		"scopes":        scopes,
	}
}

func introspectionClientBody() map[string]any {
	return map[string]any{
		"name":        "Test Introspection Client",
		"client_type": "introspection",
		"is_public":   false,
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
