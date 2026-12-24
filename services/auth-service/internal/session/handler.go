package session

import (
	"errors"
	"net/http"

	"github.com/Marvin348/auth-service/internal/transport"
	"github.com/Marvin348/trest/packages/platform/apperror"
	"github.com/Marvin348/trest/packages/platform/httpx"
)

type Handler struct {
	service       *Service
	secureCookies bool
}

func NewHandler(service *Service, secureCookies bool) *Handler {
	return &Handler{
		service:       service,
		secureCookies: secureCookies,
	}
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	cookie, err := transport.ReadSessionCookie(r)
	if err != nil && !errors.Is(err, http.ErrNoCookie) {
		httpx.WriteError(w, &apperror.AppError{
			Code:    apperror.Validation,
			Message: "Invalid session cookie",
			Cause:   err,
		})
		return
	}

	if cookie != nil && cookie.Value != "" {
		if err := h.service.Delete(r.Context(), cookie.Value); err != nil {
			httpx.WriteError(w, err)
			return
		}
	}

	transport.DeleteSessionCookie(w, h.secureCookies)

	w.WriteHeader(http.StatusNoContent)
}
