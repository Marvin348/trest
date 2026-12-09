package query

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"example.com/trest/services/deployment-service/internal/deployment"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetByID(ctx context.Context,
	deploymentID uuid.UUID) (deployment.Deployment, error) {

	const query = `
		SELECT id, request_id, project_id, application_id, image, replicas, container_port,
				  cpu_request_m, cpu_limit_m, memory_request_mi, memory_limit_mi,
				  environment, status, created_at, updated_at
		FROM deployments
		WHERE id = $1
	`

	var result deployment.Deployment

	err := r.db.QueryRow(ctx, query, deploymentID).Scan(
		&result.ID,
		&result.RequestID,
		&result.ProjectID,
		&result.ApplicationID,
		&result.Image,
		&result.Replicas,
		&result.ContainerPort,
		&result.CPURequestM,
		&result.CPULimitM,
		&result.MemoryRequestMi,
		&result.MemoryLimitMi,
		&result.Environment,
		&result.Status,
		&result.CreatedAt,
		&result.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return deployment.Deployment{}, deployment.ErrNotFound
		}

		return deployment.Deployment{}, fmt.Errorf("failed to get deployment by id: %w", err)
	}

	return result, nil
}

func (r *Repository) ListDeployments(ctx context.Context,
	applicationID uuid.UUID) ([]DeploymentDetails, error) {
	const query = `
		SELECT id, application_id, status, image, replicas, container_port,
			   cpu_request_m, cpu_limit_m, memory_request_mi, memory_limit_mi,
			   created_at, updated_at
		FROM deployments
		WHERE application_id = $1
		`

	rows, err := r.db.Query(ctx, query, applicationID)
	if err != nil {
		return nil, fmt.Errorf("query deployments by application id: %w", err)
	}
	defer rows.Close()

	deployments := make([]DeploymentDetails, 0)
	for rows.Next() {
		var result DeploymentDetails
		if err := rows.Scan(
			&result.ID,
			&result.ApplicationID,
			&result.Status,
			&result.Image,
			&result.Replicas,
			&result.ContainerPort,
			&result.CPURequestM,
			&result.CPULimitM,
			&result.MemoryRequestMi,
			&result.MemoryLimitMi,
			&result.CreatedAt,
			&result.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan deployment details: %w", err)
		}

		deployments = append(deployments, result)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate deployment details: %w", err)
	}

	return deployments, nil
}
