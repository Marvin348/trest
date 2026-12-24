package app

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/Marvin348/deployment-service/internal/deployment/command"
	"github.com/Marvin348/deployment-service/internal/deployment/query"
	"github.com/Marvin348/deployment-service/internal/eventstore"
	"github.com/Marvin348/deployment-service/internal/idempotency"
	"github.com/Marvin348/deployment-service/internal/outbox"
	"github.com/Marvin348/deployment-service/internal/platform/postgres"
	deploymentgrpc "github.com/Marvin348/deployment-service/internal/transport/grpc"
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

	idempotencyRepository := idempotency.NewRepository(pool)
	repository := command.NewRepository(pool)
	readRepository := query.NewRepository(pool)
	eventRepository := eventstore.NewRepository(pool)
	outboxRepo := outbox.NewRepository(pool)

	service := command.NewService(
		pool,
		repository,
		readRepository,
		eventRepository,
		idempotencyRepository,
		outboxRepo,
	)

	handler := deploymentgrpc.NewServer(service, readRepository)
	return runServers(handler)
}
