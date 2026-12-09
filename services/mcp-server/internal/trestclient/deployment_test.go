package trestclient

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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

func TestListDeployments(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodGet, r.Method)
			assert.Equal(t, "/applications/appli-123/deployments", r.URL.Path)

			body, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			assert.Empty(t, body)

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`[
				{
					"ID": "deploy-123",
					"ApplicationID": "appli-123",
					"Image": "nginx:stable",
					"Replicas": 2,
					"ContainerPort": 8080,
					"CPURequestM": 100,
					"CPULimitM": 250,
					"MemoryRequestMi": 256,
					"MemoryLimitMi": 512,
					"Status": "SUCCEEDED",
					"CreatedAt": "2026-12-09T10:00:00Z",
					"UpdatedAt": "2026-12-09T10:01:00Z"
				},
				{
					"ID": "deploy-456",
					"ApplicationID": "appli-123",
					"Image": "nginx:alpine",
					"Replicas": 1,
					"ContainerPort": 80,
					"CPURequestM": 50,
					"CPULimitM": 100,
					"MemoryRequestMi": 64,
					"MemoryLimitMi": 128,
					"Status": "RUNNING",
					"CreatedAt": "2026-12-09T11:00:00+01:00",
					"UpdatedAt": "2026-12-09T11:00:30+01:00"
				}
			]`))
		},
	))
	defer server.Close()

	client := New(server.URL)

	deployments, err := client.ListDeployments("appli-123")

	require.NoError(t, err)
	require.Len(t, deployments, 2)
	assert.Equal(t, DeploymentDetails{
		ID:              "deploy-123",
		ApplicationID:   "appli-123",
		Image:           "nginx:stable",
		Replicas:        2,
		ContainerPort:   8080,
		CPURequestM:     100,
		CPULimitM:       250,
		MemoryRequestMi: 256,
		MemoryLimitMi:   512,
		Status:          "SUCCEEDED",
		CreatedAt:       time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC),
		UpdatedAt:       time.Date(2026, 12, 9, 10, 1, 0, 0, time.UTC),
	}, deployments[0])
	assert.Equal(t, "deploy-456", deployments[1].ID)
	assert.Equal(t, "appli-123", deployments[1].ApplicationID)
	assert.Equal(t, "nginx:alpine", deployments[1].Image)
	assert.Equal(t, "RUNNING", deployments[1].Status)
	assert.Equal(t, int32(1), deployments[1].Replicas)
	assert.Equal(t, int32(80), deployments[1].ContainerPort)
	assert.Equal(t, int32(50), deployments[1].CPURequestM)
	assert.Equal(t, int32(100), deployments[1].CPULimitM)
	assert.Equal(t, int32(64), deployments[1].MemoryRequestMi)
	assert.Equal(t, int32(128), deployments[1].MemoryLimitMi)
	assert.True(t, deployments[1].CreatedAt.Equal(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
	assert.True(t, deployments[1].UpdatedAt.Equal(time.Date(2026, 12, 9, 10, 0, 30, 0, time.UTC)))
}

func TestListDeploymentsEmpty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()

	deployments, err := New(server.URL).ListDeployments("appli-123")

	require.NoError(t, err)
	require.NotNil(t, deployments)
	assert.Empty(t, deployments)
}

func TestListDeploymentsHTTPError(t *testing.T) {
	for _, statusCode := range []int{
		http.StatusBadRequest,
		http.StatusNotFound,
		499,
		http.StatusInternalServerError,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
	} {
		t.Run(fmt.Sprintf("status %d", statusCode), func(t *testing.T) {
			const body = `{"error":{"code":"TEST_ERROR","message":"Cannot list deployments"}}`
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(statusCode)
				_, _ = w.Write([]byte(body))
			}))
			defer server.Close()

			deployments, err := New(server.URL).ListDeployments("appli-123")

			require.ErrorContains(t, err, fmt.Sprintf("list deployments failed: status %d", statusCode))
			assert.ErrorContains(t, err, body)
			assert.Nil(t, deployments)
		})
	}
}

func TestListDeploymentsInvalidResponseBody(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"invalid JSON", `not json`},
		{"empty body", ``},
		{"object instead of list", `{"deployments":[]}`},
		{"invalid timestamp", `[{"CreatedAt":"not a timestamp"}]`},
		{"invalid replica count", `[{"Replicas":"two"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			deployments, err := New(server.URL).ListDeployments("appli-123")

			require.ErrorContains(t, err, "decode response:")
			assert.Nil(t, deployments)
		})
	}
}

func TestListDeploymentsConnectionError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	client := New(server.URL)
	server.Close()

	deployments, err := client.ListDeployments("appli-123")

	require.ErrorContains(t, err, "list deployments request:")
	assert.Nil(t, deployments)
}
