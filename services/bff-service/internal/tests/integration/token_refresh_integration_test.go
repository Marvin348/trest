package integration

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Marvin348/bff-service/internal/session"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRefreshAccessToken(t *testing.T) {
	server := mockAuthServer(t)
	projectServer := mockProjectService(t, "refreshed-access-token")
	mux, redisClient := newBFFTestRouter(t, true, server.URL+"/oauth/token", projectServer.URL)
	cookie := prepareExpiredSession(t, mux, redisClient)

	rec := requestProjectsWithSession(mux, cookie)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.JSONEq(t, `{"projects":[]}`, rec.Body.String())
}

func TestRefreshAccessTokenOnlyOnceForConcurrentRequests(t *testing.T) {
	var refreshCalls atomic.Int32

	server := mockAuthServerWithRefresh(t, func(w http.ResponseWriter, r *http.Request) {
		refreshCalls.Add(1)
		assert.Equal(t, "test-refresh-token", r.PostFormValue("refresh_token"))
		// Keep the refresh in flight while the other requests reach the BFF.
		time.Sleep(100 * time.Millisecond)
		writeTestTokens(t, w, "refreshed-access-token", "test-refresh-token")
	})

	projectServer := mockProjectService(t, "refreshed-access-token")
	mux, redisClient := newBFFTestRouter(t, true, server.URL+"/oauth/token", projectServer.URL)
	cookie := prepareExpiredSession(t, mux, redisClient)

	const requestCount = 8

	start := make(chan struct{})
	responses := make([]*httptest.ResponseRecorder, requestCount)

	var requests sync.WaitGroup
	for i := range requestCount {
		requests.Add(1)
		go func() {
			defer requests.Done()
			<-start
			responses[i] = requestProjectsWithSession(mux, cookie)
		}()
	}
	close(start)
	requests.Wait()

	for _, rec := range responses {
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		require.JSONEq(t, `{"projects":[]}`, rec.Body.String())
	}
	require.EqualValues(t, 1, refreshCalls.Load())

	// Later requests must use the token already saved in Redis.
	rec := requestProjectsWithSession(mux, cookie)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.EqualValues(t, 1, refreshCalls.Load())
}

func TestRefreshAccessTokenUsesRotatedRefreshToken(t *testing.T) {
	var refreshCalls atomic.Int32

	server := mockAuthServerWithRefresh(t, func(w http.ResponseWriter, r *http.Request) {
		expectedToken := "test-refresh-token"
		if refreshCalls.Add(1) > 1 {
			expectedToken = "rotated-refresh-token"
		}
		assert.Equal(t, expectedToken, r.PostFormValue("refresh_token"))
		writeTestTokens(t, w, "refreshed-access-token", "rotated-refresh-token")
	})
	
	projectServer := mockProjectService(t, "refreshed-access-token")
	mux, redisClient := newBFFTestRouter(t, true, server.URL+"/oauth/token", projectServer.URL)
	cookie := prepareExpiredSession(t, mux, redisClient)
	repo := session.NewRepository(redisClient)

	rec := requestProjectsWithSession(mux, cookie)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	sess, err := repo.GetByID(t.Context(), cookie.Value)
	require.NoError(t, err)
	sess.TokenExpiresAt = time.Now().Add(-time.Minute)
	require.NoError(t, repo.Update(t.Context(), cookie.Value, sess))

	rec = requestProjectsWithSession(mux, cookie)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.EqualValues(t, 2, refreshCalls.Load())
}

func TestRefreshAccessTokenRejectsMissingRefreshToken(t *testing.T) {
	server := mockAuthServerWithRefresh(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("auth service must not be called without a refresh token")
		w.WriteHeader(http.StatusInternalServerError)
	})

	projectServer := unexpectedProjectRequest(t)
	mux, redisClient := newBFFTestRouter(t, true, server.URL+"/oauth/token", projectServer.URL)
	cookie := prepareExpiredSession(t, mux, redisClient)
	repo := session.NewRepository(redisClient)

	sess, err := repo.GetByID(t.Context(), cookie.Value)
	require.NoError(t, err)
	sess.RefreshToken = nil
	require.NoError(t, repo.Update(t.Context(), cookie.Value, sess))

	rec := requestProjectsWithSession(mux, cookie)
	require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
}

func TestRefreshAccessTokenRejectsInvalidRefreshToken(t *testing.T) {
	var refreshCalls atomic.Int32

	server := mockAuthServerWithRefresh(t, func(w http.ResponseWriter, r *http.Request) {
		refreshCalls.Add(1)
		assert.Equal(t, "test-refresh-token", r.PostFormValue("refresh_token"))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, err := w.Write([]byte(`{"error":"invalid_grant"}`))
		assert.NoError(t, err)
	})
	projectServer := unexpectedProjectRequest(t)
	mux, redisClient := newBFFTestRouter(t, true, server.URL+"/oauth/token", projectServer.URL)
	cookie := prepareExpiredSession(t, mux, redisClient)

	rec := requestProjectsWithSession(mux, cookie)
	require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	require.EqualValues(t, 1, refreshCalls.Load())
}

func prepareExpiredSession(t *testing.T, mux http.Handler, redisClient *redis.Client) *http.Cookie {
	t.Helper()

	state, binding := prepareTrestCallback(t, mux)
	rec := completeTrestCallback(t, mux, "test-code", state, binding)
	require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())

	cookie := proxySessionCookie(t, rec)

	repo := session.NewRepository(redisClient)
	sess, err := repo.GetByID(t.Context(), cookie.Value)
	require.NoError(t, err)

	sess.TokenExpiresAt = time.Now().Add(-time.Minute)
	require.NoError(t, repo.Update(t.Context(), cookie.Value, sess))

	return cookie
}

func requestProjectsWithSession(mux http.Handler, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/projects", nil)
	req.AddCookie(cookie)
	req.Header.Set("Authorization", "Bearer client-supplied-token")

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	return rec
}

func unexpectedProjectRequest(t *testing.T) *httptest.Server {
	t.Helper()
	return newProjectTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("project service must not be called when the token cannot be refreshed")
		w.WriteHeader(http.StatusInternalServerError)
	})
}
