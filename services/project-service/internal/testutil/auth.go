package testutil

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"example.com/trest/services/project-service/internal/app"
	"example.com/trest/services/project-service/internal/auth"
	"github.com/stretchr/testify/assert"
)

const (
	testIntrospectionClientID     = "test-client"
	testIntrospectionClientSecret = "test-secret"
	testAccessToken               = "test-access-token"
)

func NewAuthenticatedTestRouter(
	t *testing.T,
	deps app.Dependencies,
	userID uuid.UUID,
	scopes ...string,
) *http.ServeMux {
	t.Helper()

	scope := strings.Join(scopes, " ")
	mock := http.NewServeMux()

	mock.HandleFunc("POST /oauth/introspect", func(w http.ResponseWriter, r *http.Request) {
		response := auth.IntrospectionResponse{}
		if r.PostFormValue("token") == testAccessToken {
			response = auth.IntrospectionResponse{
				Active:  true,
				Subject: userID.String(),
				Scope:   scope,
			}
		}
		w.Header().Set("Content-Type", "application/json")
		assert.NoError(t, json.NewEncoder(w).Encode(response))
	})
	server := httptest.NewServer(mock)
	t.Cleanup(server.Close)

	introspectionClient := auth.New(server.URL, testIntrospectionClientID, testIntrospectionClientSecret)
	return app.NewRouter(deps, introspectionClient)
}

func NewAuthenticatedRequest(method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, target, body)
	req.Header.Set("Authorization", "Bearer "+testAccessToken)
	return req
}
