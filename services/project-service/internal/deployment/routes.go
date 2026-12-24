package deployment

import (
	"net/http"

	"github.com/Marvin348/project-service/internal/middleware"
)

func RegisterRoutes(mux *http.ServeMux, h *Handler) {
	middleware.RegisterProtected(mux, "POST /applications/{applicationId}/deploy", "deployments:write", h.Deploy)
	middleware.RegisterProtected(mux, "GET /applications/{applicationId}/deployments", "deployments:read", h.ListDeployments)
}
