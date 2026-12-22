package auth

import (
	"net/http"
	"uuid"

	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
)

func RequireUserID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	principal, ok := PrincipalFromContext(r.Context())

	if !ok || principal.UserID == uuid.Nil() {
		w.Header().Set("WWW-Authenticate", "Bearer")

		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Unauthorized,
			Message: "Authentication required",
		})

		return uuid.Nil(), false
	}

	return principal.UserID, true
}
