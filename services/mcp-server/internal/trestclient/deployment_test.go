package trestclient

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateDeployment(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/applications/appli-123/deploy", r.URL.Path)
			assert.Equal(t, "22222222-2222-4222-8222-222222222222", r.Header.Get("Idempotency-Key"))

			body, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			assert.Empty(t, body)

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{
				"deployment_id": "deploy-123",
				"status": "QUEUED"
			}`))
		},
	))
	defer server.Close()

	client := New(server.URL)

	deployment, err := client.CreateDeployment("appli-123", "22222222-2222-4222-8222-222222222222")

	require.NoError(t, err)
	require.NotNil(t, deployment)
	assert.Equal(t, "deploy-123", deployment.DeploymentId)
	assert.Equal(t, "QUEUED", deployment.Status)
}

func TestCreateDeploymentBadRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		},
	))
	defer server.Close()

	client := New(server.URL)

	deployment, err := client.CreateDeployment("", "")

	require.ErrorContains(t, err, "status 400")
	assert.Nil(t, deployment)
}

func TestCreateDeploymentInvalidResponseBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`not json`))
		},
	))
	defer server.Close()

	client := New(server.URL)

	deployment, err := client.CreateDeployment("appli-123", "22222222-2222-4222-8222-222222222222")

	require.ErrorContains(t, err, "decode response:")
	assert.Nil(t, deployment)
}

func TestCreateDeploymentConnectionError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {},
	))

	client := New(server.URL)
	server.Close()

	deployment, err := client.CreateDeployment("appli-123", "22222222-2222-4222-8222-222222222222")

	require.ErrorContains(t, err, "create deployment request:")
	assert.Nil(t, deployment)
}
