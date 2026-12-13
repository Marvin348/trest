package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

const (
	githubTestClientID     = "test-client"
	githubTestClientSecret = "test-secret"
	githubTestRedirectURI  = "http://localhost/auth/github/callback"
)

func TestGitHubAuthorizationURL(t *testing.T) {
	provider := NewGitHubProvider(githubTestClientID, githubTestClientSecret, githubTestRedirectURI)
	verifier := oauth2.GenerateVerifier()

	authorizationURL, err := url.Parse(provider.AuthorizationURL("test-state", verifier))
	require.NoError(t, err)
	require.Equal(t, "https", authorizationURL.Scheme)
	require.Equal(t, "github.com", authorizationURL.Host)
	require.Equal(t, "/login/oauth/authorize", authorizationURL.Path)

	query := authorizationURL.Query()
	require.Equal(t, githubTestClientID, query.Get("client_id"))
	require.Equal(t, githubTestRedirectURI, query.Get("redirect_uri"))
	require.Equal(t, "code", query.Get("response_type"))
	require.Equal(t, "test-state", query.Get("state"))
	require.Equal(t, "read:user user:email", query.Get("scope"))
	require.Equal(t, "S256", query.Get("code_challenge_method"))
	require.Equal(t, oauth2.S256ChallengeFromVerifier(verifier), query.Get("code_challenge"))
	require.Empty(t, query.Get("client_secret"))
}

func TestGitHubExchangeCode(t *testing.T) {
	provider, ctx := newGitHubTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "github.com", r.Host)
		assert.Equal(t, "/login/oauth/access_token", r.URL.Path)
		assert.NoError(t, r.ParseForm())
		assert.Equal(t, "authorization_code", r.Form.Get("grant_type"))
		assert.Equal(t, "test-code", r.Form.Get("code"))
		assert.Equal(t, "test-verifier", r.Form.Get("code_verifier"))
		assert.Equal(t, githubTestRedirectURI, r.Form.Get("redirect_uri"))
		clientID, clientSecret, ok := r.BasicAuth()
		assert.True(t, ok)
		assert.Equal(t, githubTestClientID, clientID)
		assert.Equal(t, githubTestClientSecret, clientSecret)
		_, _ = w.Write([]byte(`{"access_token":"test-token","token_type":"Bearer"}`))
	})

	token, err := provider.ExchangeCode(ctx, "test-code", "test-verifier")

	require.NoError(t, err)
	require.NotNil(t, token)
	require.Equal(t, "test-token", token.AccessToken)
	require.Equal(t, "Bearer", token.TokenType)
}

func TestGitHubExchangeCodeRejectsInvalidResponses(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"rejected code", http.StatusBadRequest, `{"error":"bad_verification_code"}`},
		{"OAuth error with status 200", http.StatusOK, `{"error":"bad_verification_code"}`},
		{"server error", http.StatusServiceUnavailable, `{"error":"temporarily_unavailable"}`},
		{"invalid JSON", http.StatusOK, `not JSON`},
		{"missing access token", http.StatusOK, `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider, ctx := newGitHubTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})

			token, err := provider.ExchangeCode(ctx, "test-code", "test-verifier")

			require.ErrorContains(t, err, "exchange github code:")
			require.Nil(t, token)
		})
	}
}

func TestGitHubExchangeCodeCanceled(t *testing.T) {
	provider, ctx := newGitHubTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("canceled request should not reach the server")
	})
	ctx, cancel := context.WithCancel(ctx)
	cancel()

	token, err := provider.ExchangeCode(ctx, "test-code", "test-verifier")

	require.ErrorIs(t, err, context.Canceled)
	require.Nil(t, token)
}

func TestGitHubGetUser(t *testing.T) {
	provider, ctx := newGitHubTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "api.github.com", r.Host)
		assert.Equal(t, "/user", r.URL.Path)
		assert.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"id":123,"login":"test-user","email":"user@example.com"}`))
	})

	user, err := provider.GetUser(ctx, &oauth2.Token{AccessToken: "test-token"})

	require.NoError(t, err)
	require.Equal(t, &GitHubUser{ID: 123, Login: "test-user", Email: "user@example.com"}, user)
}

func TestGitHubGetUserWithoutPublicEmail(t *testing.T) {
	provider, ctx := newGitHubTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":123,"login":"test-user","email":null}`))
	})

	user, err := provider.GetUser(ctx, &oauth2.Token{AccessToken: "test-token"})

	require.NoError(t, err)
	require.NotNil(t, user)
	require.EqualValues(t, 123, user.ID)
	require.Empty(t, user.Email)
}

func TestGitHubGetUserHTTPError(t *testing.T) {
	for _, statusCode := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests, http.StatusInternalServerError} {
		t.Run(http.StatusText(statusCode), func(t *testing.T) {
			provider, ctx := newGitHubTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(statusCode)
				_, _ = w.Write([]byte(`{"message":"GitHub request failed"}`))
			})

			user, err := provider.GetUser(ctx, &oauth2.Token{AccessToken: "test-token"})

			require.ErrorContains(t, err, fmt.Sprintf("github user request failed: %d", statusCode))
			require.Nil(t, user)
		})
	}
}

func TestGitHubGetUserInvalidJSON(t *testing.T) {
	provider, ctx := newGitHubTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not JSON`))
	})

	user, err := provider.GetUser(ctx, &oauth2.Token{AccessToken: "test-token"})

	require.ErrorContains(t, err, "decode github user:")
	require.Nil(t, user)
}

func TestGitHubGetUserCanceled(t *testing.T) {
	provider, ctx := newGitHubTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("canceled request should not reach the server")
	})
	ctx, cancel := context.WithCancel(ctx)
	cancel()

	user, err := provider.GetUser(ctx, &oauth2.Token{AccessToken: "test-token"})

	require.ErrorIs(t, err, context.Canceled)
	require.ErrorContains(t, err, "fetch github user:")
	require.Nil(t, user)
}

func TestGitHubGetVerifiedEmail(t *testing.T) {
	provider, ctx := newGitHubTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodGet, r.Method)
		assert.Equal(t, "api.github.com", r.Host)
		assert.Equal(t, "/user/emails", r.URL.Path)
		assert.Equal(t, "Bearer test-token", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`[
            {"email":"secondary@example.com","primary":false,"verified":true},
            {"email":"  PRIMARY@EXAMPLE.COM  ","primary":true,"verified":true}
        ]`))
	})

	email, err := provider.GetVerifiedEmail(ctx, &oauth2.Token{AccessToken: "test-token"})

	require.NoError(t, err)
	require.Equal(t, "primary@example.com", email)
}

func TestGitHubGetVerifiedEmailRequiresPrimaryAndVerified(t *testing.T) {
	for _, tc := range []struct {
		name string
		body string
	}{
		{"empty list", `[]`},
		{"unverified primary", `[{"email":"user@example.com","primary":true,"verified":false}]`},
		{"verified secondary", `[{"email":"user@example.com","primary":false,"verified":true}]`},
		{"no matching email", `[
            {"email":"primary@example.com","primary":true,"verified":false},
            {"email":"secondary@example.com","primary":false,"verified":true}
        ]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider, ctx := newGitHubTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tc.body))
			})

			email, err := provider.GetVerifiedEmail(ctx, &oauth2.Token{AccessToken: "test-token"})

			require.ErrorIs(t, err, ErrNoVerifiedEmail)
			require.Empty(t, email)
		})
	}
}

func TestGitHubGetVerifiedEmailHTTPError(t *testing.T) {
	for _, statusCode := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests, http.StatusInternalServerError} {
		t.Run(http.StatusText(statusCode), func(t *testing.T) {
			provider, ctx := newGitHubTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(statusCode)
				_, _ = w.Write([]byte(`{"message":"GitHub request failed"}`))
			})

			email, err := provider.GetVerifiedEmail(ctx, &oauth2.Token{AccessToken: "test-token"})

			require.ErrorContains(t, err, fmt.Sprintf("github email request failed: %d", statusCode))
			require.Empty(t, email)
		})
	}
}

func TestGitHubGetVerifiedEmailInvalidJSON(t *testing.T) {
	provider, ctx := newGitHubTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`not JSON`))
	})

	email, err := provider.GetVerifiedEmail(ctx, &oauth2.Token{AccessToken: "test-token"})

	require.ErrorContains(t, err, "decode github emails:")
	require.Empty(t, email)
}

func TestGitHubGetVerifiedEmailCanceled(t *testing.T) {
	provider, ctx := newGitHubTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("canceled request should not reach the server")
	})
	ctx, cancel := context.WithCancel(ctx)
	cancel()

	email, err := provider.GetVerifiedEmail(ctx, &oauth2.Token{AccessToken: "test-token"})

	require.ErrorIs(t, err, context.Canceled)
	require.ErrorContains(t, err, "fetch github emails:")
	require.Empty(t, email)
}

func newGitHubTestProvider(t *testing.T, handler http.HandlerFunc) (*GitHubProvider, context.Context) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	serverURL, err := url.Parse(server.URL)
	require.NoError(t, err)

	// Keep the production URLs, but send this client's requests to the mock server.
	client := server.Client()
	transport := client.Transport
	client.Transport = githubTestRoundTripper(func(r *http.Request) (*http.Response, error) {
		request := r.Clone(r.Context())
		request.URL.Scheme = serverURL.Scheme
		request.URL.Host = serverURL.Host
		return transport.RoundTrip(request)
	})

	provider := NewGitHubProvider(githubTestClientID, githubTestClientSecret, githubTestRedirectURI)
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, client)
	return provider, ctx
}

type githubTestRoundTripper func(*http.Request) (*http.Response, error)

func (f githubTestRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}
