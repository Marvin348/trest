package middleware

import (
	"net/http"
	"strings"
	"uuid"

	"example.com/trest/services/project-service/internal/auth"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
)

func RequireAuth(client *auth.Client) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			parts := strings.Fields(authHeader)

			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
				w.Header().Set("WWW-Authenticate", "Bearer")

				httpx.WriteError(w, &apperror.AppError{
					Code:    apperror.Unauthorized,
					Message: "Authentication required",
				})
				return
			}
			accessToken := parts[1]

			result, err := client.Introspect(r.Context(), accessToken)
			if err != nil {
				httpx.WriteError(w, &apperror.AppError{
					Code:    apperror.Unavailable,
					Message: "Authentication service unavailable",
				})
				return
			}

			userID, err := uuid.Parse(result.Subject)
			if !result.Active || err != nil || userID == uuid.Nil() {
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)

				httpx.WriteError(w, &apperror.AppError{
					Code:    apperror.Unauthorized,
					Message: "Invalid or expired access token",
				})
				return
			}

			principal := auth.Principal{
				UserID: userID,
				Scopes: strings.Fields(result.Scope),
			}

			ctx := auth.WithPrincipal(r.Context(), principal)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
