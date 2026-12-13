package oauthflow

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

const flowKeyPrefix = "oauth:github:"

func oauthKey(state string) string {
	hash := sha256.Sum256([]byte(state))
	return flowKeyPrefix + hex.EncodeToString(hash[:])
}

func (r *Repository) Save(ctx context.Context, state string,
	flow OAuthFlow,
	ttl time.Duration) error {
	data, err := json.Marshal(flow)
	if err != nil {
		return fmt.Errorf("marshal oauth flow: %w", err)
	}

	err = r.db.Set(ctx, oauthKey(state), data, ttl).Err()
	if err != nil {
		return fmt.Errorf("save oauth flow to redis: %w", err)
	}

	return nil
}

func (r *Repository) Get(ctx context.Context, state string) (*OAuthFlow, error) {
	data, err := r.db.GetDel(ctx, oauthKey(state)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, ErrFlowNotFound
		}

		return nil, fmt.Errorf("get oauth flow from redis: %w", err)
	}

	var flow OAuthFlow
	if err := json.Unmarshal(data, &flow); err != nil {
		return nil, fmt.Errorf("unmarshal oauth flow: %w", err)
	}

	return &flow, nil
}
