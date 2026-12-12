package app

import (
	"net/http"

	"github.com/Marvin348/internal/session"
	"github.com/Marvin348/internal/user"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func RegisterRoutes(mux *http.ServeMux, pool *pgxpool.Pool,
	redisClient *redis.Client, secureCookies bool) {
	sessionRepo := session.NewRepository(redisClient)
	sessionService := session.NewService(sessionRepo)

	registerUserRoutes(mux, pool, sessionService, secureCookies)
	registerSessionRoutes(mux, sessionService, secureCookies)
}

func registerUserRoutes(mux *http.ServeMux, pool *pgxpool.Pool,
	sessionService *session.Service, secureCookies bool) {
	repo := user.NewRepository(pool)
	service := user.NewService(repo, sessionService)
	handler := user.NewHandler(service, secureCookies)

	user.RegisterRoutes(mux, handler)
}

func registerSessionRoutes(mux *http.ServeMux, service *session.Service, 
	secureCookies bool) {
	handler := session.NewHandler(service, secureCookies)
	session.RegisterRoutes(mux, handler)
}
