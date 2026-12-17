package integration

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOAuthFlowWithPasswordLogin(t *testing.T) {
	router, _ := newLoginTestRouter(t, false)
	client := createOAuthClient(t)
	createLoginTestUser(t, router)

	loginFlow := startAuthorization(t, router, client, nil)
	require.Equal(t, "/login", loginFlow.RedirectURL.Path)

	credentials, err := json.Marshal(map[string]string{
		"email": loginTestEmail, "password": loginTestPassword,
	})
	require.NoError(t, err)

	login := loginWithRawBody(t, router, string(credentials), loginFlow.ID)
	require.Equal(t, http.StatusSeeOther, login.Code, login.Body.String())

	resumeURL, err := login.Result().Location()
	require.NoError(t, err)
	require.Equal(t, "/oauth/resume", resumeURL.Path)
	require.Equal(t, loginFlow.ID, resumeURL.Query().Get("flow_id"))

	sessionCookie := loginSessionCookie(t, login)

	resume := resumeAuthorization(t, router, resumeURL.Query().Get("flow_id"), sessionCookie, loginFlow.BindingCookie)
	require.Equal(t, http.StatusFound, resume.Code, resume.Body.String())
	
	authorizeURL, err := resume.Result().Location()
	require.NoError(t, err)
	require.Equal(t, "/oauth/authorize", authorizeURL.Path)

	consentFlow := readAuthorizationFlow(t, requestAuthorization(t, router, authorizeURL.Query(), sessionCookie))
	require.Equal(t, "/consent", consentFlow.RedirectURL.Path)
	require.NotEqual(t, loginFlow.ID, consentFlow.ID)
	consentFlow.State = loginFlow.State

	get := httptest.NewRequest(http.MethodGet, "/oauth/consent?flow_id="+url.QueryEscape(consentFlow.ID), nil)
	consent := requestConsent(t, router, get, sessionCookie, consentFlow.BindingCookie)
	require.Equal(t, http.StatusOK, consent.Code, consent.Body.String())

	code := approveConsent(t, router, consentFlow, sessionCookie)
	tokens := exchangeAuthorizationCode(t, router, client, code, loginFlow.CodeVerifier)
	assertIssuedTokens(t, tokens, client.Scopes)
}
