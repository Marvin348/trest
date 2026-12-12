package testutil

import (
	"context"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// StartRedis starts an isolated test instance and cleans up the client and
// container automatically when the test ends.
func StartRedis(t *testing.T) *goredis.Client {
	t.Helper()

	ctx, cancel := context.WithTimeout(
		context.Background(), time.Minute,
	)
	defer cancel()

	const password = "trest_auth_test"

	container, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "redis:8.12.2-alpine",
			ExposedPorts: []string{"6379/tcp"},
			Cmd:          []string{"redis-server", "--requirepass", password},
			WaitingFor:   wait.ForListeningPort("6379/tcp").WithStartupTimeout(30 * time.Second),
		},
		Started: true,
	})
	if container != nil {
		t.Cleanup(func() {
			require.NoError(t, testcontainers.TerminateContainer(container))
		})
	}
	require.NoError(t, err, "start redis container")

	addr, err := container.Endpoint(ctx, "")
	require.NoError(t, err, "get redis address")

	client := goredis.NewClient(&goredis.Options{Addr: addr, Password: password})
	t.Cleanup(func() {
		require.NoError(t, client.Close())
	})

	require.NoError(t, client.Ping(ctx).Err(), "ping redis")

	return client
}
