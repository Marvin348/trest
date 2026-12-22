package project

import (
	"context"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, ownerID uuid.UUID, name string) (Project, error) {
	var project Project

	err := r.db.QueryRow(ctx,
		`INSERT INTO projects (name, owner_id)
	     VALUES ($1, $2)
	     RETURNING id, name, created_at, updated_at`,
		name,
		ownerID,
	).Scan(
		&project.ID,
		&project.Name,
		&project.CreatedAt,
		&project.UpdatedAt,
	)

	if err != nil {
		return Project{}, fmt.Errorf("create project: %w", err)
	}

	return project, nil
}
