package application

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, ownerID uuid.UUID, data CreateApplicationData) (Application, error) {
	const query = `
		INSERT INTO applications (
			project_id, plan_id, name, image, container_port, cpu_request_m, cpu_limit_m,
			memory_request_mi, memory_limit_mi, replicas
		)
		SELECT p.id, $3, $4, $5, $6, $7, $8, $9, $10, $11
		FROM projects p
		WHERE p.id = $1 AND p.owner_id = $2
		RETURNING id, project_id, plan_id, name, image, container_port, cpu_request_m, cpu_limit_m,
		          memory_request_mi, memory_limit_mi, replicas, created_at, updated_at
	`

	var application Application

	err := r.db.QueryRow(ctx, query,
		data.ProjectID,
		ownerID,
		data.PlanID,
		data.Name,
		data.Image,
		data.ContainerPort,
		data.CPURequestM,
		data.CPULimitM,
		data.MemoryRequestMi,
		data.MemoryLimitMi,
		data.Replicas,
	).Scan(
		&application.ID,
		&application.ProjectID,
		&application.PlanID,
		&application.Name,
		&application.Image,
		&application.ContainerPort,
		&application.CPURequestM,
		&application.CPULimitM,
		&application.MemoryRequestMi,
		&application.MemoryLimitMi,
		&application.Replicas,
		&application.CreatedAt,
		&application.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Application{}, ErrProjectNotFound
		}

		var pgErr *pgconn.PgError

		if errors.As(err, &pgErr) {
			switch {
			case pgErr.Code == "23505" &&
				pgErr.ConstraintName == "uq_application_project_name":
				return Application{}, ErrDuplicateApplication

			case pgErr.Code == "23503" &&
				pgErr.ConstraintName == "fk_application_project":
				return Application{}, ErrProjectNotFound

			case pgErr.Code == "23503" &&
				pgErr.ConstraintName == "fk_application_plan":
				return Application{}, ErrPlanNotFound
			}
		}

		return Application{}, fmt.Errorf("insert application: %w", err)
	}

	return application, nil
}

func (r *Repository) FindOwnedDeployConfigByID(
	ctx context.Context,
	id, ownerID uuid.UUID,
) (ApplicationDeployConfig, error) {
	const query = `
		SELECT a.id, a.project_id, a.image, a.replicas, a.cpu_request_m, a.cpu_limit_m,
		       a.memory_request_mi, a.memory_limit_mi, a.container_port
		FROM applications a
		JOIN projects p ON p.id = a.project_id
		WHERE a.id = $1 AND p.owner_id = $2
	`

	var app ApplicationDeployConfig

	err := r.db.QueryRow(ctx, query, id, ownerID).Scan(
		&app.ID,
		&app.ProjectID,
		&app.Image,
		&app.Replicas,
		&app.CPURequestM,
		&app.CPULimitM,
		&app.MemoryRequestMi,
		&app.MemoryLimitMi,
		&app.ContainerPort,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ApplicationDeployConfig{}, fmt.Errorf(
				"application %s: %w", id, ErrNotFound)
		}
		return ApplicationDeployConfig{}, fmt.Errorf(
			"find application by id: %w",
			err,
		)
	}

	return app, nil
}

func (r *Repository) ExistsOwnedByID(ctx context.Context, id, ownerID uuid.UUID) (bool, error) {
	const query = `
		SELECT EXISTS (
			SELECT 1
			FROM applications a
			JOIN projects p ON p.id = a.project_id
			WHERE a.id = $1 AND p.owner_id = $2
		)
	`

	var exists bool
	err := r.db.QueryRow(ctx, query, id, ownerID).Scan(&exists)
	if err != nil {
		return false, err
	}

	return exists, nil
}
