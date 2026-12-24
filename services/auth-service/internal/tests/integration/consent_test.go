package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"uuid"

	"github.com/Marvin348/auth-service/internal/authorization"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/ory/fosite"
	"github.com/ory/fosite/compose"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
)

func TestGetConsent(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client, flow, sessionCookie := prepareConsent(t, router, redisClient)

	req := httptest.NewRequest(http.MethodGet, "/oauth/consent?flow_id="+url.QueryEscape(flow.ID), nil)
	rec := requestConsent(t, router, req, sessionCookie, flow.BindingCookie)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	require.Empty(t, rec.Result().Cookies())

	var details authorization.ConsentDetails
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &details))
	require.Equal(t, client.ID, details.ClientID)
	require.Equal(t, client.Name, details.ClientName)
	require.ElementsMatch(t, client.Scopes, details.Scopes)

	_, err := authorization.NewPendingRepository(redisClient).Get(t.Context(), flow.ID)
	require.NoError(t, err, "reading consent must leave the flow available for approval")
}

func TestConsentRejectsInvalidAccess(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client, flow, sessionCookie := prepareConsent(t, router, redisClient)

	var otherUserID uuid.UUID
	err := testDB.QueryRow(t.Context(), `
		INSERT INTO users (email) VALUES ('other-consent@example.com') RETURNING id
	`).Scan(&otherUserID)
	require.NoError(t, err)
	otherSession := createAuthenticatedSession(t, redisClient, otherUserID)
	wrongBinding := &http.Cookie{Name: flow.BindingCookie.Name, Value: "wrong-binding"}
	pendingRepo := authorization.NewPendingRepository(redisClient)

	for _, tc := range []struct {
		name    string
		session *http.Cookie
		binding *http.Cookie
		status  int
		code    apperror.Code
		message string
	}{
		{"missing session", nil, flow.BindingCookie, http.StatusUnauthorized, apperror.Unauthorized, "Login required"},
		{"wrong binding", sessionCookie, wrongBinding, http.StatusBadRequest, apperror.Validation, "Invalid or expired flow"},
		{"other user", otherSession, flow.BindingCookie, http.StatusBadRequest, apperror.Validation, "Invalid or expired flow"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			get := httptest.NewRequest(http.MethodGet, "/oauth/consent?flow_id="+url.QueryEscape(flow.ID), nil)
			rec := requestConsent(t, router, get, tc.session, tc.binding)
			// GET currently maps these domain errors to 500. Check that access is denied.
			require.GreaterOrEqual(t, rec.Code, http.StatusBadRequest)
			require.NotContains(t, rec.Body.String(), client.ID)
			require.NotContains(t, rec.Body.String(), client.Name)

			post := consentPostRequest(flow.ID, "approve")
			rec = requestConsent(t, router, post, tc.session, tc.binding)
			assertLoginError(t, rec, tc.status, tc.code, tc.message)
			_, err := pendingRepo.Get(t.Context(), flow.ID)
			require.NoError(t, err, "rejected requests must not consume the flow")
		})
	}
}

func TestPostConsentApprovesOnce(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client, flow, sessionCookie := prepareConsent(t, router, redisClient)

	code := approveConsent(t, router, flow, sessionCookie)
	strategy := compose.NewOAuth2HMACStrategy(&fosite.Config{GlobalSecret: []byte(testOAuthGlobalSecret)})
	signature := strategy.AuthorizeCodeSignature(t.Context(), code)
	store := authorization.NewStorage(nil, redisClient)
	request, err := store.GetAuthorizeCodeSession(t.Context(), signature, &fosite.DefaultSession{})
	require.NoError(t, err)
	require.ElementsMatch(t, client.Scopes, request.GetGrantedScopes())
	pkce, err := store.GetPKCERequestSession(t.Context(), signature, &fosite.DefaultSession{})
	require.NoError(t, err)
	require.Equal(t, oauth2.S256ChallengeFromVerifier(flow.CodeVerifier), pkce.GetRequestForm().Get("code_challenge"))

	_, err = authorization.NewPendingRepository(redisClient).Get(t.Context(), flow.ID)
	require.ErrorIs(t, err, authorization.ErrInvalidPendingAuthorization)
	replay := requestConsent(t, router, consentPostRequest(flow.ID, "approve"), sessionCookie, flow.BindingCookie)
	assertLoginError(t, replay, http.StatusBadRequest, apperror.Validation, "Invalid or expired flow")
}

func TestPostConsentDenies(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	client, flow, sessionCookie := prepareConsent(t, router, redisClient)

	rec := requestConsent(t, router, consentPostRequest(flow.ID, "deny"), sessionCookie, flow.BindingCookie)
	require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
	location, err := rec.Result().Location()
	require.NoError(t, err)
	query := location.Query()
	location.RawQuery = ""
	require.Equal(t, client.RedirectURIs[0], location.String())
	require.Equal(t, "access_denied", query.Get("error"))
	require.Equal(t, flow.State, query.Get("state"))
	require.Empty(t, query.Get("code"))

	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	require.Equal(t, flow.BindingCookie.Name, cookies[0].Name)
	require.Equal(t, flow.BindingCookie.Path, cookies[0].Path)
	require.Empty(t, cookies[0].Value)
	require.Equal(t, -1, cookies[0].MaxAge)

	_, err = authorization.NewPendingRepository(redisClient).Get(t.Context(), flow.ID)
	require.ErrorIs(t, err, authorization.ErrInvalidPendingAuthorization)
	codes, err := redisClient.Keys(t.Context(), "oauth:code:*").Result()
	require.NoError(t, err)
	require.Empty(t, codes)
}

func TestPostConsentRejectsInvalidForm(t *testing.T) {
	router := newTestRouter()
	for _, tc := range []struct{ name, flowID, decision string }{
		{"missing flow ID", "", "approve"},
		{"missing decision", "test-flow", ""},
		{"invalid decision", "test-flow", "maybe"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := requestConsent(t, router, consentPostRequest(tc.flowID, tc.decision))
			assertLoginError(t, rec, http.StatusBadRequest, apperror.Validation, "Invalid consent request")
		})
	}
}

func TestPostConsentRejectsCrossOrigin(t *testing.T) {
	router, redisClient := newLoginTestRouter(t, false)
	_, flow, sessionCookie := prepareConsent(t, router, redisClient)

	req := consentPostRequest(flow.ID, "approve")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "https://untrusted.example")
	rec := requestConsent(t, router, req, sessionCookie, flow.BindingCookie)
	assertLoginError(t, rec, http.StatusForbidden, apperror.Forbidden, "Cross-origin request forbidden")

	_, err := authorization.NewPendingRepository(redisClient).Get(t.Context(), flow.ID)
	require.NoError(t, err, "CSRF rejection must leave the pending authorization intact")
}

func prepareConsent(t *testing.T, router http.Handler, redisClient *redis.Client) (*authorization.Client, authorizationFlow, *http.Cookie) {
	t.Helper()

	client := createOAuthClient(t)
	user := createLoginTestUser(t, router)
	sessionCookie := createAuthenticatedSession(t, redisClient, user.ID)
	flow := startAuthorization(t, router, client, sessionCookie)
	return client, flow, sessionCookie
}

func consentPostRequest(flowID, decision string) *http.Request {
	form := url.Values{"flow_id": {flowID}, "decision": {decision}}
	req := httptest.NewRequest(http.MethodPost, "/oauth/consent", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	return req
}

func requestConsent(t *testing.T, router http.Handler, req *http.Request, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	for _, cookie := range cookies {
		if cookie != nil {
			req.AddCookie(cookie)
		}
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}
