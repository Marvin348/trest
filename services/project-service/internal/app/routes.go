package app

import (
	"net/http"

	deploymentv1 "example.com/trest/contracts/deployment/v1"
	"example.com/trest/services/project-service/internal/application"
	"example.com/trest/services/project-service/internal/auth"
	"example.com/trest/services/project-service/internal/deployment"
	"example.com/trest/services/project-service/internal/middleware"
	"example.com/trest/services/project-service/internal/plan"
	"example.com/trest/services/project-service/internal/project"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Dependencies struct {
	DB               *pgxpool.Pool
	DeploymentClient deploymentv1.DeploymentServiceClient
}

func NewRouter(deps Dependencies, client *auth.Client) *http.ServeMux {
	mux := http.NewServeMux()
	protectedMux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})

	RegisterRoutes(protectedMux, deps)

	mux.Handle("/", middleware.RequireAuth(client)(protectedMux))

	return mux
}

func RegisterRoutes(mux *http.ServeMux, deps Dependencies) {
	registerProjectRoutes(mux, deps.DB)
	registerApplicationRoutes(mux, deps.DB)
	registerDeploymentRoutes(mux, deps)

	mux.Handle("GET /metrics", promhttp.Handler())
}

func registerProjectRoutes(mux *http.ServeMux, pool *pgxpool.Pool) {
	repo := project.NewRepository(pool)
	service := project.NewService(repo)
	handler := project.NewHandler(service)

	project.RegisterProjectRoutes(mux, handler)
}

func registerApplicationRoutes(mux *http.ServeMux, pool *pgxpool.Pool) {
	repo := application.NewRepository(pool)
	planRepo := plan.NewRepository(pool)

	service := application.NewService(repo, planRepo)
	handler := application.NewHandler(service)

	application.RegisterRoutes(mux, handler)
}

func registerDeploymentRoutes(mux *http.ServeMux, deps Dependencies) {
	applicationRepo := application.NewRepository(deps.DB)

	service := deployment.NewService(
		applicationRepo, deps.DeploymentClient)

	handler := deployment.NewHandler(service)

	deployment.RegisterRoutes(mux, handler)
}
