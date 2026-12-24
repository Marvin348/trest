package session

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
