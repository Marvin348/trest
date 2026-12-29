package session

import "net/http"

func RegisterRoutes(mux *http.ServeMux, h *Handler, requireSession func(http.Handler) http.Handler) {
	mux.Handle("POST /auth/logout", requireSession(http.HandlerFunc(h.Logout)))
}
