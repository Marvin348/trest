package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

type Client struct {
	config     *oauth2.Config
	httpClient *http.Client
	revokeURL  string
}

func NewClient(
	clientID string,
	clientSecret string,
	redirectURI string,
	authorizeURL string,
	tokenURL string,
	revokeURL string,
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
		revokeURL: revokeURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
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

func (c *Client) RevokeToken(
	ctx context.Context,
	token string,
	tokenTypeHint string,
) error {
	data := url.Values{}
	data.Set("token", token)

	if tokenTypeHint != "" {
		data.Set("token_type_hint", tokenTypeHint)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.revokeURL,
		strings.NewReader(data.Encode()),
	)
	if err != nil {
		return fmt.Errorf("create revoke request: %w", err)
	}

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(c.config.ClientID, c.config.ClientSecret)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("execute revoke request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected revoke status: %d", resp.StatusCode)
	}

	return nil
}
