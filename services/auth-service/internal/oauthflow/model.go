package oauthflow

type OAuthFlow struct {
	CodeVerifier           string `json:"code_verifier"`
	BrowserBinding         string `json:"browser_binding"`
	PendingAuthorizationID string `json:"pending_authorization_id,omitempty"`
}

type CreatedFlow struct {
	State          string
	BrowserBinding string
	CodeVerifier   string
}
