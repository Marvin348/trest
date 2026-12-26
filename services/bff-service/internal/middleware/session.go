package middleware

import (
	"context"
	"errors"
	"net/http"

	"github.com/Marvin348/bff-service/internal/session"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
)

type AccessTokenProvider interface {
	GetAccessToken(ctx context.Context, sessionID string) (string, error)
}

func RequireSession(s AccessTokenProvider) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sessCookie, err := r.Cookie("trest_bff_session")
			if err != nil || sessCookie.Value == "" {
				httpx.WriteError(w, &apperror.AppError{
					Code:    apperror.Unauthorized,
					Message: "Authentication required",
				})
				return
			}

			accessToken, err := s.GetAccessToken(r.Context(), sessCookie.Value)
			if err != nil {
				if errors.Is(err, session.ErrSessionNotFound) ||
					errors.Is(err, session.ErrSessionExpired) ||
					errors.Is(err, session.ErrAccessTokenExpired) ||
					errors.Is(err, session.ErrRefreshTokenNotFound) {

					httpx.WriteError(w, &apperror.AppError{
						Code:    apperror.Unauthorized,
						Message: "Authentication required",
					})
					return
				}

				httpx.WriteError(w, err)
				return
			}

			r.Header.Set("Authorization", "Bearer "+accessToken)
			next.ServeHTTP(w, r)
		})
	}
}
