package app

import (
	"net/http"
	"os"

	"github.com/Marvin348/auth-service/internal/authorization"
	"github.com/Marvin348/auth-service/internal/oauthflow"
	"github.com/Marvin348/auth-service/internal/provider"
	"github.com/Marvin348/auth-service/internal/session"
	"github.com/Marvin348/auth-service/internal/user"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func RegisterRoutes(mux *http.ServeMux, pool *pgxpool.Pool,
	redisClient *redis.Client, secureCookies bool,
	globalSecret []byte, adminToken string) {
	sessionRepo := session.NewRepository(redisClient)
	sessionService := session.NewService(sessionRepo)

	registerUserRoutes(mux, pool, redisClient, sessionService, secureCookies)
	registerSessionRoutes(mux, sessionService, secureCookies)
	registerOAuthRoutes(mux, pool, redisClient, globalSecret, secureCookies, adminToken)
}

func registerUserRoutes(mux *http.ServeMux, pool *pgxpool.Pool,
	redisClient *redis.Client, sessionService *session.Service, secureCookies bool) {
	oauthRepo := oauthflow.NewRepository(redisClient)
	oauthService := oauthflow.NewService(oauthRepo)
	githubProvider := newGitHubProvider()

	repo := user.NewRepository(pool)
	service := user.NewService(repo, sessionService, oauthService, githubProvider)
	handler := user.NewHandler(service, secureCookies, oauthService, githubProvider)

	user.RegisterRoutes(mux, handler)
}

func registerSessionRoutes(mux *http.ServeMux, service *session.Service,
	secureCookies bool) {
	handler := session.NewHandler(service, secureCookies)
	session.RegisterRoutes(mux, handler)
}

func newGitHubProvider() *provider.GitHubProvider {
	return provider.NewGitHubProvider(
		os.Getenv("GITHUB_CLIENT_ID"),
		os.Getenv("GITHUB_CLIENT_SECRET"),
		os.Getenv("GITHUB_REDIRECT_URI"),
	)
}

func registerOAuthRoutes(mux *http.ServeMux, pool *pgxpool.Pool,
	redisClient *redis.Client, globalSecret []byte, secureCookies bool,
	adminToken string) {
	sessionRepo := session.NewRepository(redisClient)
	sessionService := session.NewService(sessionRepo)

	pendingRepo := authorization.NewPendingRepository(redisClient)

	repo := authorization.NewRepository(pool)
	storage := authorization.NewStorage(repo, redisClient)

	oauthProvider, hasher := authorization.NewOAuthProvider(storage, globalSecret)
	service := authorization.NewService(oauthProvider, sessionService, pendingRepo, repo, hasher)
	handler := authorization.NewHandler(oauthProvider, service, secureCookies)

	authorization.RegisterRoutes(mux, handler, adminToken)
}
