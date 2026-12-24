package application

import (
	"net/http"

	"github.com/Marvin348/project-service/internal/middleware"
)

func RegisterRoutes(mux *http.ServeMux, h *Handler) {
	middleware.RegisterProtected(mux, "POST /projects/{projectId}/applications", "applications:write", h.Create)
}
