package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"errors"

	"example.com/trest/services/project-service/internal/platform/deploymentgrpc"
	"example.com/trest/services/project-service/internal/platform/monitoring"
	"example.com/trest/services/project-service/internal/platform/postgres"
	"github.com/joho/godotenv"
)

func Run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load .env: %w", err)
	}

	databaseURL := os.Getenv("DATABASE_URL")

	if databaseURL == "" {
		return fmt.Errorf("DATABASE_URL is missing")
	}

	pool, err := postgres.NewPool(context.Background(), databaseURL)

	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	})

	client, conn, err := deploymentgrpc.NewClient("deployment-grpc:50051")
	if err != nil {
		return fmt.Errorf("create deployment grpc client: %w", err)
	}
	defer conn.Close()

	RegisterRoutes(mux, Dependencies{
		DB:               pool,
		DeploymentClient: client,
	})

	slog.Info("Project Service starting", "port", 8080)

	return http.ListenAndServe(":8080", monitoring.HTTPMetrics(mux))
}
