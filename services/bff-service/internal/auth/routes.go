package auth

import "net/http"

func RegisterRoutes(mux *http.ServeMux, h *Handler) {
	mux.HandleFunc("GET /auth/trest", h.StartTrestLogin)
	mux.HandleFunc("GET /auth/trest/callback", h.TrestCallback)
}
