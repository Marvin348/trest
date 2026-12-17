package authorization

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ory/fosite"
	fositestorage "github.com/ory/fosite/storage"
	"github.com/redis/go-redis/v9"
)

//go:embed storage_transaction.lua
var commitTokenTransactionLua string

var commitTokenTransaction = redis.NewScript(commitTokenTransactionLua)

type tokenTransactionKey struct{}

// Changes stay in memory until Commit. Checks prevent two requests from
// consuming the same code or refresh token, or racing with family revocation.
type tokenTransaction struct {
	Checks  map[string]string     `json:"checks"`
	Sets    map[string][]string   `json:"sets"`
	Writes  map[string]tokenWrite `json:"writes"`
	Deletes []string              `json:"deletes"`
	Indexes []tokenIndex          `json:"indexes"`
	closed  bool
}

type tokenWrite struct {
	Data    string `json:"data"`
	TTL     int64  `json:"ttl"`
	KeepTTL bool   `json:"keep_ttl"`
}

type tokenIndex struct {
	Key       string `json:"key"`
	Signature string `json:"signature"`
	TTL       int64  `json:"ttl"`
}

// Keep the request JSON intact when only the active flag changes.
type storedTokenState struct {
	Request         json.RawMessage `json:"request"`
	Active          bool            `json:"active"`
	AccessSignature string          `json:"access_signature,omitempty"`
}

func (s *Storage) BeginTX(ctx context.Context) (context.Context, error) {
	if ctx.Value(tokenTransactionKey{}) != nil {
		return nil, errors.New("token transaction already started")
	}

	tx := &tokenTransaction{
		Checks:  make(map[string]string),
		Sets:    make(map[string][]string),
		Writes:  make(map[string]tokenWrite),
		Deletes: []string{},
		Indexes: []tokenIndex{},
	}
	return context.WithValue(ctx, tokenTransactionKey{}, tx), nil
}

func (s *Storage) Commit(ctx context.Context) error {
	tx, ok := ctx.Value(tokenTransactionKey{}).(*tokenTransaction)
	if !ok || tx.closed {
		return errors.New("no active token transaction")
	}
	defer func() { tx.closed = true }()

	data, err := json.Marshal(tx)
	if err != nil {
		return fmt.Errorf("marshal token transaction: %w", err)
	}

	result, err := commitTokenTransaction.Run(ctx, s.redisClient, nil, string(data)).Int()
	if err != nil {
		return fmt.Errorf("commit token transaction: %w", err)
	}
	if result != 1 {
		return fosite.ErrSerializationFailure
	}
	return nil
}

func (s *Storage) Rollback(ctx context.Context) error {
	if tx, ok := ctx.Value(tokenTransactionKey{}).(*tokenTransaction); ok {
		// Nothing has been written to Redis yet.
		tx.closed = true
	}
	return nil
}

// Fosite supplies the transaction context for token exchange and refresh.
// Standalone storage calls use the same commit path in their own transaction.
func (s *Storage) withTokenTransaction(ctx context.Context,
	change func(*tokenTransaction) error) error {
	if tx, ok := ctx.Value(tokenTransactionKey{}).(*tokenTransaction); ok {
		if tx.closed {
			return errors.New("token transaction already finished")
		}
		return change(tx)
	}

	ctx, err := s.BeginTX(ctx)
	if err != nil {
		return err
	}
	defer s.Rollback(ctx)

	if err := change(ctx.Value(tokenTransactionKey{}).(*tokenTransaction)); err != nil {
		return err
	}
	return s.Commit(ctx)
}

func (tx *tokenTransaction) saveToken(key, indexKey, signature string,
	data []byte, ttl time.Duration) {
	tx.Writes[key] = tokenWrite{Data: string(data), TTL: ttl.Milliseconds()}
	tx.Indexes = append(tx.Indexes, tokenIndex{
		Key: indexKey, Signature: signature, TTL: ttl.Milliseconds(),
	})
}

func (s *Storage) deactivateToken(ctx context.Context, tx *tokenTransaction,
	key string, inactiveError error) (*storedTokenState, error) {
	data, err := s.redisClient.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		return nil, fosite.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read token state: %w", err)
	}

	var stored storedTokenState
	if err := json.Unmarshal([]byte(data), &stored); err != nil {
		return nil, fmt.Errorf("decode token state: %w", err)
	}
	if !stored.Active && inactiveError != nil {
		return nil, inactiveError
	}

	stored.Active = false
	updated, err := json.Marshal(stored)
	if err != nil {
		return nil, fmt.Errorf("encode token state: %w", err)
	}

	tx.Checks[key] = data
	tx.Writes[key] = tokenWrite{Data: string(updated), KeepTTL: true}
	return &stored, nil
}

func (s *Storage) tokenSignatures(ctx context.Context, tx *tokenTransaction,
	indexKey string) ([]string, error) {
	signatures, err := s.redisClient.SMembers(ctx, indexKey).Result()
	if err != nil {
		return nil, fmt.Errorf("read token index: %w", err)
	}
	if signatures == nil {
		signatures = []string{}
	}
	tx.Sets[indexKey] = signatures
	return signatures, nil
}

var _ fositestorage.Transactional = (*Storage)(nil)
