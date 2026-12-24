package integration

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/Marvin348/auth-service/internal/tests/testutil"
	"github.com/jackc/pgx/v5/pgxpool"
)

var testDB *pgxpool.Pool

func TestMain(m *testing.M) {
	os.Exit(runIntegrationTests(m))
}

func runIntegrationTests(m *testing.M) int {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	pool, cleanup, err := testutil.StartPostgres(ctx)
	if err != nil {
		slog.Error("setup integration database", "error", err)
		return 1
	}
	defer cleanup()

	testDB = pool
	return m.Run()
}
