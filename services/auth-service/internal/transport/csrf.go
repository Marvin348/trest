package transport

import (
	"net/http"

	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
)

func CSRF(next http.Handler) http.Handler {
	csrf := http.NewCrossOriginProtection()
	csrf.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Forbidden,
			Message: "Cross-origin request forbidden",
		})
	}))

	return csrf.Handler(next)
}
