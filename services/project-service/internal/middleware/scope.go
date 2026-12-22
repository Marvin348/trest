package middleware

import (
	"net/http"
	"slices"
	"uuid"

	"example.com/trest/services/project-service/internal/auth"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
)

func RequireScope(
	requiredScope string,
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, ok := auth.PrincipalFromContext(r.Context())
		if !ok || principal.UserID == uuid.Nil() {
			w.Header().Set("WWW-Authenticate", "Bearer")

			httpx.WriteError(w, &apperror.AppError{
				Code:    apperror.Unauthorized,
				Message: "Authentication required",
			})
			return
		}

		if !slices.Contains(principal.Scopes, requiredScope) {
			w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_scope"`)

			httpx.WriteError(w, &apperror.AppError{
				Code:    apperror.Forbidden,
				Message: "missing scope",
			})
			return
		}

		next.ServeHTTP(w, r)
	})
}

func RegisterProtected(
	mux *http.ServeMux,
	pattern, scope string,
	handler http.HandlerFunc,
) {
	mux.Handle(pattern, RequireScope(scope, handler))
}
