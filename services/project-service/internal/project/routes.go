package project

import (
	"net/http"

	"github.com/Marvin348/project-service/internal/middleware"
)

func RegisterProjectRoutes(mux *http.ServeMux, h *Handler) {
	middleware.RegisterProtected(mux, "POST /projects", "projects:write", h.Create)
}
