package main

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"fmt"

	"github.com/Marvin348/trest/services/mcp-server/internal/tools"
	"github.com/Marvin348/trest/services/mcp-server/internal/trestclient"
	"github.com/joho/godotenv"
	"github.com/modelcontextprotocol/go-sdk/mcp"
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

	apiURL := os.Getenv("TREST_API_URL")
	if apiURL == "" {
		return errors.New("TREST_API_URL is required")
	}

	client := trestclient.New(apiURL)

	server := mcp.NewServer(
		&mcp.Implementation{
			Name:    "trest-mcp",
			Version: "0.1.0",
		},
		nil,
	)

	tools.RegisterProjectTools(server, client)
	tools.RegisterApplicationTools(server, client)
	tools.RegisterDeploymentTools(server, client)

	return server.Run(
		context.Background(),
		&mcp.StdioTransport{},
	)
}
