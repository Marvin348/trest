package command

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

func (r *Repository) CreateWithTx(ctx context.Context, tx pgx.Tx,
	data CreateDeploymentParams,
	deploymentID uuid.UUID) (deployment.Deployment, error) {

	const query = `
		INSERT INTO deployments (id, request_id, project_id, application_id, image, 
			replicas, container_port, cpu_request_m, cpu_limit_m, memory_request_mi, 
			memory_limit_mi
		)
		VALUES($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (request_id) DO NOTHING
		RETURNING id, request_id, project_id, application_id, image, replicas, container_port,
				  cpu_request_m, cpu_limit_m, memory_request_mi, memory_limit_mi,
				  status, created_at, updated_at
		`

	var result deployment.Deployment

	err := tx.QueryRow(ctx, query,
		deploymentID,
		data.RequestID,
		data.ProjectID,
		data.ApplicationID,
		data.Image,
		data.Replicas,
		data.ContainerPort,
		data.CPURequestM,
		data.CPULimitM,
		data.MemoryRequestMi,
		data.MemoryLimitMi,
	).Scan(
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
		&result.Status,
		&result.CreatedAt,
		&result.UpdatedAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return deployment.Deployment{}, deployment.ErrAlreadyExists
	}

	if err != nil {
		return deployment.Deployment{}, fmt.Errorf("insert deployment: %w", err)
	}

	return result, nil
}

func (r *Repository) GetByRequestID(ctx context.Context,
	requestID uuid.UUID) (deployment.Deployment, error) {

	const query = `
		SELECT id, request_id, project_id, application_id, image, replicas, container_port,
				  cpu_request_m, cpu_limit_m, memory_request_mi, memory_limit_mi,
				  environment, status, created_at, updated_at
		FROM deployments
		WHERE request_id = $1
	`

	var result deployment.Deployment

	err := r.db.QueryRow(ctx, query, requestID).Scan(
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

		return deployment.Deployment{}, fmt.Errorf("failed to get deployment by request id: %w", err)
	}

	return result, nil
}

func (r *Repository) UpdateStatus(ctx context.Context,
	tx pgx.Tx, deploymentID uuid.UUID, status string) error {
	const query = `
			UPDATE deployments
			SET status = $1, updated_at = NOW()
			WHERE id = $2
		`

	tag, err := tx.Exec(ctx, query, status, deploymentID)
	if err != nil {
		return fmt.Errorf("update deployment status: %w", err)
	}

	if tag.RowsAffected() == 0 {
		return deployment.ErrNotFound
	}

	return nil
}

func (r *Repository) ListRunningIDs(ctx context.Context) ([]uuid.UUID, error) {
	const query = `
		SELECT id
		FROM deployments
		WHERE status = 'RUNNING'
		AND updated_at < NOW() - INTERVAL '5 minutes'
		ORDER BY updated_at ASC
		`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query running deployment ids: %w", err)
	}
	defer rows.Close()

	var ids []uuid.UUID

	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan deployment id: %w", err)
		}

		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate running deployment ids: %w", err)
	}

	return ids, nil
}
