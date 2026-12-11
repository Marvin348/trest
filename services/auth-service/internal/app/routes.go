package app

import (
	"net/http"

	"github.com/Marvin348/internal/user"
	"github.com/jackc/pgx/v5/pgxpool"
)

func RegisterRoutes(mux *http.ServeMux, pool *pgxpool.Pool) {
	registerUserRoutes(mux, pool)
}

func registerUserRoutes(mux *http.ServeMux, pool *pgxpool.Pool) {
	repo := user.NewRepository(pool)
	service := user.NewService(repo)
	handler := user.NewHandler(service)

	user.RegisterRoutes(mux, handler)
}
