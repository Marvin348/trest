package authorization

import "time"

type RegisterClientInput struct {
	Name         string   `json:"name" validate:"required,min=2,max=100"`
	IsPublic     *bool    `json:"is_public"`
	RedirectURIs []string `json:"redirect_uris" validate:"unique,dive,required,oauth_redirect_uri"`
	Scopes       []string `json:"scopes" validate:"required,min=1,unique,dive,oneof=openid profile email projects:read projects:write"`
}

type CreateClientParams struct {
	Name          string
	IsPublic      bool
	SecretHash    *string
	RedirectURIs  []string
	Scopes        []string
	GrantTypes    []string
	ResponseTypes []string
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
	CreatedAt     time.Time `json:"created_at"`
}
