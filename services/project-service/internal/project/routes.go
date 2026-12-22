package project

import (
	"net/http"

	"example.com/trest/services/project-service/internal/middleware"
)

func RegisterProjectRoutes(mux *http.ServeMux, h *Handler) {
	middleware.RegisterProtected(mux, "POST /projects", "projects:write", h.Create)
}
