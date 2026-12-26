package auth

import (
	"context"

	"golang.org/x/oauth2"
)

type Client struct {
	config *oauth2.Config
}

func NewClient(
	clientID string,
	clientSecret string,
	redirectURI string,
	authorizeURL string,
	tokenURL string,
	scopes []string,
) *Client {
	return &Client{
		config: &oauth2.Config{
			ClientID:     clientID,
			ClientSecret: clientSecret,
			RedirectURL:  redirectURI,
			Scopes:       scopes,
			Endpoint: oauth2.Endpoint{
				AuthURL:   authorizeURL,
				TokenURL:  tokenURL,
				AuthStyle: oauth2.AuthStyleInHeader,
			},
		},
	}
}

func (c *Client) AuthorizationURL(state, verifier string) string {
	return c.config.AuthCodeURL(
		state,
		oauth2.S256ChallengeOption(verifier),
	)
}

func (c *Client) ExchangeCode(ctx context.Context,
	code, verifier string) (*oauth2.Token, error) {
	return c.config.Exchange(
		ctx,
		code,
		oauth2.VerifierOption(verifier),
	)
}

func (c *Client) RefreshToken(
	ctx context.Context,
	refreshToken string,
) (*oauth2.Token, error) {
	token := &oauth2.Token{
		RefreshToken: refreshToken,
	}

	return c.config.TokenSource(ctx, token).Token()
}
