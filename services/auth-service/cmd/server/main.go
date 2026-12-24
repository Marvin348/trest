package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"

	"github.com/Marvin348/auth-service/internal/app"
	"github.com/Marvin348/auth-service/internal/platform/postgres"
	"github.com/Marvin348/auth-service/internal/platform/redis"
	"github.com/Marvin348/auth-service/internal/transport"
	"github.com/joho/godotenv"
)

func main() {
	if err := run(); err != nil {
		slog.Error("Application failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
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

	slog.Info("Successfully connected to auth database")

	redisAddr := os.Getenv("REDIS_ADDR")
	redisPassword := os.Getenv("REDIS_PASSWORD")

	if redisAddr == "" || redisPassword == "" {
		return fmt.Errorf("redis configuration is missing")
	}

	redisClient, err := redis.NewClient(
		context.Background(),
		redisAddr,
		redisPassword,
	)
	if err != nil {
		return fmt.Errorf("connect redis: %w", err)
	}
	defer redisClient.Close()

	slog.Info("Successfully connected to redis")

	secureCookies := os.Getenv("APP_ENV") != "development"

	globalSecret, err := hex.DecodeString(
		os.Getenv("OAUTH_GLOBAL_SECRET"),
	)

	if err != nil || len(globalSecret) != 32 {
		log.Fatal("invalid OAUTH_GLOBAL_SECRET")
	}

	adminToken := os.Getenv("ADMIN_REGISTRATION_TOKEN")
	if adminToken == "" {
		log.Fatal("ADMIN_REGISTRATION_TOKEN is missing")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	app.RegisterRoutes(mux, pool, redisClient, secureCookies, globalSecret, adminToken)

	server := &http.Server{
		Addr:    ":8085",
		Handler: transport.CSRF(mux),
	}

	slog.Info("Starting auth-server", "addr", server.Addr)
	return server.ListenAndServe()
}
