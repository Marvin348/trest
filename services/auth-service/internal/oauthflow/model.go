package oauthflow

type OAuthFlow struct {
	CodeVerifier   string `json:"code_verifier"`
	BrowserBinding string `json:"browser_binding"`
}

type CreatedFlow struct {
	State          string
	BrowserBinding string
	CodeVerifier   string
}
