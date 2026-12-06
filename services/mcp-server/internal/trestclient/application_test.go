package trestclient

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateApplication(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/projects/proj-123/applications", r.URL.Path)
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

			var body ApplicationRequest

			err := json.NewDecoder(r.Body).Decode(&body)

			assert.NoError(t, err)
			assert.Equal(t, "backend", body.Name)
			assert.Equal(t, "nginx:stable", body.Image)
			assert.Equal(t, "plan-1", body.PlanID)
			assert.Equal(t, 80, body.ContainerPort)

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{
				"id": "app-123",
				"name": "backend",
				"image": "nginx:stable",
				"plan_id": "plan-1",
				"container_port": 80
			}`))
		},
	))
	defer server.Close()

	client := New(server.URL)

	application, err := client.CreateApplication("proj-123", ApplicationRequest{
		Name:          "backend",
		Image:         "nginx:stable",
		PlanID:        "plan-1",
		ContainerPort: 80,
	})

	require.NoError(t, err)
	require.Equal(t, "app-123", application.ID)
	require.Equal(t, "backend", application.Name)
	require.Equal(t, "nginx:stable", application.Image)
	require.Equal(t, "plan-1", application.PlanID)
	require.Equal(t, 80, application.ContainerPort)
}

func TestCreateApplicationBadRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		},
	))
	defer server.Close()

	client := New(server.URL)

	application, err := client.CreateApplication("", ApplicationRequest{})
	require.ErrorContains(t, err, "status 400")
	assert.Nil(t, application)
}

func TestCreateApplicationInvalidResponseBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`not json`))
		},
	))
	defer server.Close()

	client := New(server.URL)

	application, err := client.CreateApplication("proj-123", ApplicationRequest{
		Name:          "backend",
		Image:         "nginx:stable",
		PlanID:        "plan-1",
		ContainerPort: 80,
	})

	require.ErrorContains(t, err, "decode response:")
	assert.Nil(t, application)
}

func TestCreateApplicationConnectionErr(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {},
	))

	client := New(server.URL)
	server.Close()

	application, err := client.CreateApplication("proj-123", ApplicationRequest{
		Name:          "backend",
		Image:         "nginx:stable",
		PlanID:        "plan-1",
		ContainerPort: 80,
	})

	require.ErrorContains(t, err, "create application request:")
	assert.Nil(t, application)
}
