package session

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Repository struct {
	db *redis.Client
}

func NewRepository(db *redis.Client) *Repository {
	return &Repository{
		db: db,
	}
}

const bffSessionPrefix = "bff:session:"

func bffSessionKey(sessionID string) string {
	hash := sha256.Sum256([]byte(sessionID))
	return bffSessionPrefix + hex.EncodeToString(hash[:])
}

func (r *Repository) Save(ctx context.Context, sessionID string,
	session Session, ttl time.Duration) error {
	data, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("marshal bff session: %w", err)
	}

	err = r.db.Set(ctx, bffSessionKey(sessionID), data, ttl).Err()
	if err != nil {
		return fmt.Errorf("save bff session to redis: %w", err)
	}

	return nil
}

func (r *Repository) GetByID(ctx context.Context, sessionID string) (*Session, error) {
	data, err := r.db.Get(ctx, bffSessionKey(sessionID)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, ErrSessionNotFound
		}
		return nil, fmt.Errorf("redis get bff session: %w", err)
	}

	var session Session
	if err := json.Unmarshal(data, &session); err != nil {
		return nil, fmt.Errorf("unmarshal bff session: %w", err)
	}

	return &session, nil
}

func (r *Repository) Update(ctx context.Context, sessionID string, sess *Session) error {
	data, err := json.Marshal(sess)
	if err != nil {
		return fmt.Errorf("marshal session: %w", err)
	}

	res, err := r.db.SetArgs(ctx, bffSessionKey(sessionID), data, redis.SetArgs{
		Mode:    "XX",
		KeepTTL: true,
	}).Result()

	if errors.Is(err, redis.Nil) {
		return ErrSessionNotFound
	}

	if err != nil {
		return fmt.Errorf("redis set xx keepttl: %w", err)
	}

	if res != "OK" {
		return fmt.Errorf("unexpected redis set result: %q", res)
	}

	return nil
}

func (r *Repository) Delete(ctx context.Context, sessionID string) error {
	if err := r.db.Del(ctx, bffSessionKey(sessionID)).Err(); err != nil {
		return fmt.Errorf("delete bff session: %w", err)
	}

	return nil
}
