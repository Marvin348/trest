package authorization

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

type PendingRepository struct {
	redisClient *redis.Client
}

func NewPendingRepository(redisClient *redis.Client) *PendingRepository {
	return &PendingRepository{
		redisClient: redisClient,
	}
}

func pendingAuthorizeKey(flowID string) string {
	hash := sha256.Sum256([]byte(flowID))
	return "oauth:pending:" + hex.EncodeToString(hash[:])
}

func (p *PendingRepository) Save(ctx context.Context,
	flowID string, pending PendingAuthorization,
	ttl time.Duration) error {
	data, err := json.Marshal(pending)
	if err != nil {
		return fmt.Errorf("marshal pending authorization: %w", err)
	}

	err = p.redisClient.Set(ctx, pendingAuthorizeKey(flowID), data, ttl).Err()
	if err != nil {
		return fmt.Errorf("save pending authorization: %w", err)
	}

	return nil
}

func (r *PendingRepository) Consume(ctx context.Context,
	flowID string, browserBinding string,
	purpose string, userID string,
) (*PendingAuthorization, error) {
	key := pendingAuthorizeKey(flowID)

	data, err := r.redisClient.Eval(ctx, `
        local data = redis.call("GET", KEYS[1])

        if not data then
            return nil
        end

        local stored = cjson.decode(data)

        if stored.browser_binding ~= ARGV[1] then
            return nil
        end

		 if stored.purpose ~= ARGV[2] then
            return nil
        end

		if stored.purpose == "consent" then
            if ARGV[3] == "" or stored.user_id ~= ARGV[3] then
                return nil
            end
        end

        redis.call("DEL", KEYS[1])

        return data
    `, []string{key}, browserBinding, purpose, userID).Text()

	if errors.Is(err, redis.Nil) {
		return nil, ErrInvalidPendingAuthorization
	}

	if err != nil {
		return nil, fmt.Errorf("consume pending authorization: %w", err)
	}

	var pending PendingAuthorization

	if err := json.Unmarshal([]byte(data), &pending); err != nil {
		return nil, fmt.Errorf("unmarshal pending authorization: %w", err)
	}

	return &pending, nil
}

func (r *PendingRepository) Get(
	ctx context.Context,
	flowID string,
) (*PendingAuthorization, error) {
	key := pendingAuthorizeKey(flowID)

	data, err := r.redisClient.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, ErrInvalidPendingAuthorization
	}

	if err != nil {
		return nil, fmt.Errorf("get pending authorization: %w", err)
	}

	var pending PendingAuthorization

	if err := json.Unmarshal(data, &pending); err != nil {
		return nil, fmt.Errorf("unmarshal pending authorization: %w", err)
	}

	return &pending, nil
}
