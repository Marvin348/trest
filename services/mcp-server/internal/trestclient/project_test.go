package trestclient

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateProject(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/projects", r.URL.Path)
			assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

			var body struct {
				Name string `json:"name"`
			}

			err := json.NewDecoder(r.Body).Decode(&body)
			assert.NoError(t, err)
			assert.Equal(t, "Harbor", body.Name)

			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"proj-123","name":"Harbor"}`))
		},
	))
	defer server.Close()

	client := New(server.URL)

	project, err := client.CreateProject("Harbor")
	require.NoError(t, err)
	require.NotNil(t, project)
	assert.Equal(t, "proj-123", project.ID)
	assert.Equal(t, "Harbor", project.Name)
}

func TestCreateProjectBadRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
		},
	))
	defer server.Close()

	client := New(server.URL)

	project, err := client.CreateProject("")
	require.ErrorContains(t, err, "status 400")
	assert.Nil(t, project)
}

func TestCreateProjectInvalidResponseBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`not json`))
		},
	))
	defer server.Close()

	client := New(server.URL)

	project, err := client.CreateProject("Harbor")
	require.ErrorContains(t, err, "decode response:")
	assert.Nil(t, project)
}

func TestCreateProjectConnectionError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {},
	))

	client := New(server.URL)
	server.Close()

	project, err := client.CreateProject("Harbor")
	require.ErrorContains(t, err, "create project request:")
	assert.Nil(t, project)
}
