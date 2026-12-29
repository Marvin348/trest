package authorization

import (
	"net/http"

	"github.com/Marvin348/auth-service/internal/middleware"
)

func RegisterRoutes(mux *http.ServeMux, h *Handler, adminToken string) {
	mux.Handle(
		"POST /admin/oauth/clients",
		middleware.AdminMiddleware(adminToken)(
			http.HandlerFunc(h.RegisterClient),
		),
	)

	mux.HandleFunc("GET /oauth/authorize", h.Authorize)
	mux.HandleFunc("POST /oauth/consent", h.Consent)
	mux.HandleFunc("GET /oauth/consent", h.GetConsent)
	mux.HandleFunc("POST /oauth/token", h.Token)
	mux.HandleFunc("GET /oauth/resume", h.Resume)
	mux.HandleFunc("POST /oauth/introspect", h.Introspect)
	mux.HandleFunc("POST /oauth/revoke", h.Revoke)
}
