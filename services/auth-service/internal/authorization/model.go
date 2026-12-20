package authorization

import (
	"time"

	"github.com/ory/fosite"
)

type Client struct {
	ID            string
	Name          string
	SecretHash    *string
	RedirectURIs  []string
	Scopes        []string
	GrantTypes    []string
	ResponseTypes []string
	IsPublic      bool
	ClientType    string
	CreatedAt     time.Time
}

const (
	ClientTypeOAuth         = "oauth"
	ClientTypeIntrospection = "introspection"
)

type AuthorizeCodeSession struct {
	Request fosite.Requester `json:"request"`
	Active  bool             `json:"active"`
}

type RefreshTokenSession struct {
	Request         fosite.Requester `json:"request"`
	AccessSignature string           `json:"access_signature"`
	Active          bool             `json:"active"`
}

type PendingAuthorization struct {
	Query          string `json:"query"`
	BrowserBinding string `json:"browser_binding"`
	UserID         string `json:"user_id,omitempty"`
	Purpose        string `json:"purpose"`
}

const (
	PurposeLogin   = "login"
	PurposeConsent = "consent"
)

type PendingAuthorizationResult struct {
	FlowID         string
	BrowserBinding string
	Purpose        string
}

type ConsentDetails struct {
	ClientID   string   `json:"client_id"`
	ClientName string   `json:"client_name"`
	Scopes     []string `json:"scopes"`
}
