package authorization

import "net/http"

func RegisterRoutes(mux *http.ServeMux, h *Handler) {
	mux.HandleFunc("GET /oauth/authorize", h.Authorize)
	mux.HandleFunc("POST /oauth/consent", h.Consent)
	mux.HandleFunc("GET /oauth/consent", h.GetConsent)
	mux.HandleFunc("POST /oauth/token", h.Token)
	mux.HandleFunc("GET /oauth/resume", h.Resume)
}
