package testutil

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

func NewGitHubMockContext(t *testing.T,
	handler http.HandlerFunc,
) context.Context {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}))
	t.Cleanup(server.Close)

	serverURL, err := url.Parse(server.URL)
	require.NoError(t, err)

	client := server.Client()
	transport := client.Transport

	client.Transport = githubTestRoundTripper(func(r *http.Request) (*http.Response, error) {
		request := r.Clone(r.Context())
		request.URL.Scheme = serverURL.Scheme
		request.URL.Host = serverURL.Host

		return transport.RoundTrip(request)
	})

	return context.WithValue(context.Background(), oauth2.HTTPClient, client)
}

type githubTestRoundTripper func(*http.Request) (*http.Response, error)

func (f githubTestRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}
