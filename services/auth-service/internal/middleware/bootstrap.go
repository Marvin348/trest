package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
)

func AdminMiddleware(expectedToken string) func(http.Handler) http.Handler {
	expectedBytes := []byte(expectedToken)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")

			const prefix = "Bearer "
			if !strings.HasPrefix(authHeader, prefix) {
				httpx.WriteError(w, &apperror.AppError{
					Code:    apperror.Unauthorized,
					Message: "invalid or missing admin registration token",
				})
				return
			}

			token := strings.TrimPrefix(authHeader, prefix)

			if expectedToken == "" ||
				token == "" ||
				subtle.ConstantTimeCompare([]byte(token), expectedBytes) != 1 {
				httpx.WriteError(w, &apperror.AppError{
					Code:    apperror.Unauthorized,
					Message: "invalid or missing admin registration token",
				})
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
