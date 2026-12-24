package authorization

import "time"

type RegisterClientInput struct {
	Name         string   `json:"name" validate:"required,min=2,max=100"`
	IsPublic     *bool    `json:"is_public" validate:"required"`
	RedirectURIs []string `json:"redirect_uris" validate:"unique,dive,required,oauth_redirect_uri"`
	Scopes       []string `json:"scopes" validate:"unique,dive,oneof=openid profile email offline_access projects:read projects:write applications:read applications:write deployments:read deployments:write"`
	ClientType   string   `json:"client_type" validate:"required,oneof=oauth introspection"`
}

type CreateClientParams struct {
	Name          string
	IsPublic      bool
	SecretHash    *string
	RedirectURIs  []string
	Scopes        []string
	GrantTypes    []string
	ResponseTypes []string
	ClientType    string
}

type RegisterClientResponse struct {
	ClientID      string    `json:"client_id"`
	ClientSecret  *string   `json:"client_secret,omitempty"`
	Name          string    `json:"name"`
	IsPublic      bool      `json:"is_public"`
	RedirectURIs  []string  `json:"redirect_uris"`
	Scopes        []string  `json:"scopes"`
	GrantTypes    []string  `json:"grant_types"`
	ResponseTypes []string  `json:"response_types"`
	ClientType    string    `json:"client_type"`
	CreatedAt     time.Time `json:"created_at"`
}
