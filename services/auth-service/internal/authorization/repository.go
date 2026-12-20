package authorization

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) GetByID(
	ctx context.Context,
	id string,
) (*Client, error) {
	const query = `
		SELECT id, name, secret_hash, redirect_uris, scopes,
			grant_types, response_types, is_public, created_at, client_types
		FROM oauth_clients
		WHERE id = $1
	`

	var client Client

	err := r.db.QueryRow(ctx, query, id).Scan(
		&client.ID,
		&client.Name,
		&client.SecretHash,
		&client.RedirectURIs,
		&client.Scopes,
		&client.GrantTypes,
		&client.ResponseTypes,
		&client.IsPublic,
		&client.CreatedAt,
		&client.ClientType,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrClientNotFound
		}

		return nil, fmt.Errorf("get client by id: %w", err)
	}

	return &client, nil
}

func (r *Repository) Save(ctx context.Context,
	params CreateClientParams) (*Client, error) {
	const query = `
		INSERT INTO oauth_clients (
			name,
			is_public,
			secret_hash,
			redirect_uris,
			scopes,
			grant_types,
			response_types,
			client_types
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, name, secret_hash, redirect_uris, scopes,
			grant_types, response_types, is_public, created_at, client_types
	`

	var client Client

	err := r.db.QueryRow(ctx, query,
		params.Name,
		params.IsPublic,
		params.SecretHash,
		params.RedirectURIs,
		params.Scopes,
		params.GrantTypes,
		params.ResponseTypes,
		params.ClientType,
	).Scan(
		&client.ID,
		&client.Name,
		&client.SecretHash,
		&client.RedirectURIs,
		&client.Scopes,
		&client.GrantTypes,
		&client.ResponseTypes,
		&client.IsPublic,
		&client.CreatedAt,
		&client.ClientType,
	)

	if err != nil {
		return nil, fmt.Errorf("insert oauth client: %w", err)
	}

	return &client, nil
}
