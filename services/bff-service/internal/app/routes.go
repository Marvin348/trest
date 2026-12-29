package app

import (
	"net/http"

	"github.com/Marvin348/bff-service/internal/auth"
	"github.com/Marvin348/bff-service/internal/middleware"
	"github.com/Marvin348/bff-service/internal/oauthflow"
	"github.com/Marvin348/bff-service/internal/session"
	"github.com/redis/go-redis/v9"
)

func RegisterRoutes(mux *http.ServeMux, redisClient *redis.Client,
	client *auth.Client, secureCookies bool, encryptionKey []byte, keyID string,
	projectProxy http.Handler) {
	sessionRepo := session.NewRepository(redisClient)
	sessionService := session.NewService(sessionRepo, client, encryptionKey, keyID)

	registerAuthRoutes(mux, redisClient, sessionService, client, secureCookies)
	registerSessionRoutes(mux, sessionService, secureCookies)
	registerProxyRoutes(mux, sessionService, projectProxy)
}

func registerAuthRoutes(mux *http.ServeMux, redisClient *redis.Client,
	sessionService *session.Service, client *auth.Client, secureCookies bool) {
	flowRepo := oauthflow.NewRepository(redisClient)
	flowService := oauthflow.NewService(flowRepo)

	service := auth.NewService(sessionService, flowService, client)
	handler := auth.NewHandler(service, flowService, secureCookies, client)

	auth.RegisterRoutes(mux, handler)
}

func registerSessionRoutes(mux *http.ServeMux, service *session.Service, secureCookies bool) {
	handler := session.NewHandler(service, secureCookies)
	session.RegisterRoutes(mux, handler, middleware.RequireSession(service))
}

func registerProxyRoutes(
	mux *http.ServeMux,
	sessionService *session.Service,
	projectProxy http.Handler,
) {
	protectedProxy := middleware.RequireSession(sessionService)(projectProxy)
	mux.Handle("/", protectedProxy)
}
