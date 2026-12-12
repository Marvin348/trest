package user

import "net/http"

func RegisterRoutes(mux *http.ServeMux, h *Handler) {
	mux.HandleFunc("POST /auth/register", h.Registration)
	mux.HandleFunc("POST /auth/login", h.Login)
}
