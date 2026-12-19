package authorization

import (
	"context"
	"fmt"
	"net/url"

	"github.com/go-playground/validator/v10"
	"github.com/ory/fosite"
)

func newValidator() *validator.Validate {
	validate := validator.New(validator.WithRequiredStructEnabled())
	if err := validate.RegisterValidationCtx("oauth_redirect_uri", validRedirectURI); err != nil {
		panic(fmt.Errorf("register OAuth redirect URI validation: %w", err))
	}
	return validate
}

func validRedirectURI(ctx context.Context, field validator.FieldLevel) bool {
	uri, err := url.Parse(field.Field().String())
	if err != nil || uri.Hostname() == "" || uri.User != nil {
		return false
	}
	return fosite.IsValidRedirectURI(uri) && fosite.IsRedirectURISecureStrict(ctx, uri)
}
