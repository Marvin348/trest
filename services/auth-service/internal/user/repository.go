package user

import (
	"context"
	"errors"
	"fmt"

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

func (r *Repository) CreateWithPassword(ctx context.Context,
	email, passwordHash string) (*User, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	const insertUser = `
		INSERT INTO users (email)
		VALUES ($1)
		RETURNING id, email, created_at
	`

	var created User
	err = tx.QueryRow(ctx, insertUser, email).Scan(
		&created.ID,
		&created.Email,
		&created.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) &&
			pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
			return nil, ErrDuplicateEmail
		}

		return nil, fmt.Errorf("insert user: %w", err)
	}

	const insertCredentials = `
		INSERT INTO user_credentials (user_id, password_hash)
		VALUES ($1, $2)
	`

	if _, err := tx.Exec(ctx, insertCredentials, created.ID, passwordHash); err != nil {
		return nil, fmt.Errorf("insert user credentials: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}

	return &created, nil
}

func (r *Repository) FindByEmail(ctx context.Context,
	email string) (*LoginCredentials, error) {
	const query = `
		SELECT u.id, c.password_hash
		FROM users u
		JOIN user_credentials c ON c.user_id = u.id
		WHERE u.email = $1
	`

	var loginCredentials LoginCredentials

	err := r.db.QueryRow(ctx, query, email).Scan(
		&loginCredentials.UserID,
		&loginCredentials.PasswordHash,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find user with password by email: %w", err)
	}

	return &loginCredentials, nil
}

func (r *Repository) FindByIdentity(ctx context.Context, provider string,
	providerUserID string) (*User, error) {
	const query = `
			SELECT u.id, u.email, u.created_at
			FROM users u
			JOIN user_identities i ON i.user_id = u.id
			WHERE i.provider = $1 AND i.provider_user_id = $2
		`

	var user User
	err := r.db.QueryRow(ctx, query, provider, providerUserID).Scan(
		&user.ID,
		&user.Email,
		&user.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("identity %s (%s): %w",
				provider, providerUserID, ErrUserNotFound)
		}

		return nil, fmt.Errorf("find user with provider and providerUserID: %w", err)
	}

	return &user, nil
}

func (r *Repository) CreateWithIdentity(ctx context.Context,
	email, provider, providerUserID string) (*User, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	const insertUser = `
		INSERT INTO users (email)
		VALUES ($1)
		RETURNING id, email, created_at
		`

	var created User
	err = tx.QueryRow(ctx, insertUser, email).Scan(
		&created.ID,
		&created.Email,
		&created.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) &&
			pgErr.Code == "23505" && pgErr.ConstraintName == "users_email_key" {
			return nil, ErrDuplicateEmail
		}

		return nil, fmt.Errorf("insert user: %w", err)
	}

	const insertIdentity = `
		INSERT INTO user_identities (user_id, provider, provider_user_id)
		VALUES ($1, $2, $3)
	`

	_, err = tx.Exec(ctx, insertIdentity, created.ID, provider, providerUserID)
	if err != nil {
		return nil, fmt.Errorf("insert user identities: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}

	return &created, nil
}
