package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/Marvin348/bff-service/internal/app"
	"github.com/Marvin348/bff-service/internal/auth"
	"github.com/Marvin348/bff-service/internal/platform/redis"
	"github.com/Marvin348/bff-service/internal/proxy"
	"github.com/Marvin348/bff-service/internal/transport"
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

	encodedKey := os.Getenv("BFF_ENCRYPTION_KEY")
	if encodedKey == "" {
		return fmt.Errorf("BFF_ENCRYPTION_KEY is missing")
	}
	encryptionKey, err := hex.DecodeString(encodedKey)
	if err != nil || len(encryptionKey) != 32 {
		return fmt.Errorf("BFF_ENCRYPTION_KEY must be a hex-encoded 32-byte key")
	}

	keyID := os.Getenv("BFF_ENCRYPTION_KEY_ID")
	if keyID == "" {
		return fmt.Errorf("BFF_ENCRYPTION_KEY_ID is missing")
	}

	projectServiceURL := os.Getenv("PROJECT_SERVICE_URL")
	if projectServiceURL == "" {
		return fmt.Errorf("PROJECT_SERVICE_URL is missing")
	}
	projectProxy, err := proxy.New(projectServiceURL)
	if err != nil {
		return fmt.Errorf("create project proxy: %w", err)
	}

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

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	client := auth.NewClient(
		os.Getenv("TREST_CLIENT_ID"),
		os.Getenv("TREST_CLIENT_SECRET"),
		os.Getenv("TREST_REDIRECT_URI"),
		os.Getenv("TREST_AUTHORIZE_URL"),
		os.Getenv("TREST_TOKEN_URL"),
		os.Getenv("TREST_REVOKE_URL"),
		strings.Fields(os.Getenv("TREST_SCOPES")),
	)
	secureCookies := os.Getenv("APP_ENV") != "development"

	app.RegisterRoutes(mux, redisClient, client, secureCookies, encryptionKey, keyID, projectProxy)

	server := &http.Server{
		Addr:    ":8095",
		Handler: transport.CSRF(mux),
	}

	slog.Info("Starting bff-server", "addr", server.Addr)
	return server.ListenAndServe()
}
