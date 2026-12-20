package authorization

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ory/fosite"
	"github.com/redis/go-redis/v9"
)

type Storage struct {
	repo        *Repository
	redisClient *redis.Client
}

func NewStorage(repo *Repository, redisClient *redis.Client) *Storage {
	return &Storage{
		repo:        repo,
		redisClient: redisClient,
	}
}

func (s *Storage) GetClient(ctx context.Context,
	id string) (fosite.Client, error) {
	client, err := s.repo.GetByID(ctx, id)
	if err != nil {
		if errors.Is(err, ErrClientNotFound) {
			return nil, fosite.ErrNotFound
		}

		return nil, err
	}

	expectedType, ok := ctx.Value(clientTypeContextKey{}).(string)
	if !ok {
		expectedType = ClientTypeOAuth
	}

	if client.ClientType != expectedType {
		return nil, fosite.ErrNotFound
	}

	var secret []byte
	if client.SecretHash != nil {
		secret = []byte(*client.SecretHash)
	}

	return &fosite.DefaultClient{
		ID:            client.ID,
		Secret:        secret,
		RedirectURIs:  client.RedirectURIs,
		GrantTypes:    client.GrantTypes,
		ResponseTypes: client.ResponseTypes,
		Scopes:        client.Scopes,
		Public:        client.IsPublic,
	}, nil
}

func (s *Storage) CreateAuthorizeCodeSession(
	ctx context.Context,
	signature string,
	request fosite.Requester,
) error {
	stored := AuthorizeCodeSession{
		Request: request,
		Active:  true,
	}

	data, err := json.Marshal(stored)
	if err != nil {
		return fmt.Errorf("marshal authorize code session: %w", err)
	}

	key := codeAuthorizeKey(signature)

	err = s.redisClient.Set(ctx, key, data, authorizeCodeTTL).Err()
	if err != nil {
		return fmt.Errorf("save authorize code session: %w", err)
	}

	return nil
}

func (s *Storage) GetAuthorizeCodeSession(
	ctx context.Context,
	signature string,
	session fosite.Session,
) (fosite.Requester, error) {
	key := codeAuthorizeKey(signature)

	data, err := s.redisClient.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, fosite.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get authorize code session: %w", err)
	}

	stored := AuthorizeCodeSession{
		Request: &fosite.Request{
			Client:  &fosite.DefaultClient{},
			Session: session,
		},
	}

	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, fmt.Errorf("unmarshal authorize code session: %w", err)
	}

	if !stored.Active {
		return stored.Request, fosite.ErrInvalidatedAuthorizeCode
	}

	return stored.Request, nil
}

func (s *Storage) InvalidateAuthorizeCodeSession(
	ctx context.Context,
	signature string,
) error {
	return s.withTokenTransaction(ctx, func(tx *tokenTransaction) error {
		_, err := s.deactivateToken(ctx, tx, codeAuthorizeKey(signature), fosite.ErrInvalidatedAuthorizeCode)
		if err != nil {
			return fmt.Errorf("invalidate authorize code: %w", err)
		}
		tx.Deletes = append(tx.Deletes, pkeAuthorizeKey(signature))
		return nil
	})
}

func (s *Storage) CreatePKCERequestSession(
	ctx context.Context,
	signature string,
	request fosite.Requester,
) error {
	data, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("marshal pkce session: %w", err)
	}

	key := pkeAuthorizeKey(signature)

	if err := s.redisClient.Set(ctx, key, data, pkceTTL).Err(); err != nil {
		return fmt.Errorf("save pkce session: %w", err)
	}

	return nil
}

func (s *Storage) GetPKCERequestSession(
	ctx context.Context,
	signature string,
	session fosite.Session,
) (fosite.Requester, error) {
	key := pkeAuthorizeKey(signature)

	data, err := s.redisClient.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, fosite.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get pkce session: %w", err)
	}

	request := &fosite.Request{
		Client:  &fosite.DefaultClient{},
		Session: session,
	}

	if err := json.Unmarshal(data, request); err != nil {
		return nil, fmt.Errorf("unmarshal pkce session: %w", err)
	}

	return request, nil
}

func (s *Storage) DeletePKCERequestSession(
	ctx context.Context,
	signature string,
) error {
	// Fosite calls this during validation, before BeginTX. Delete the PKCE
	// data with InvalidateAuthorizeCodeSession instead, so failed exchanges
	// leave both the code and its verifier data available for a retry.
	return nil
}

func (s *Storage) CreateAccessTokenSession(
	ctx context.Context,
	signature string,
	request fosite.Requester,
) error {
	data, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("marshal access token session: %w", err)
	}

	return s.withTokenTransaction(ctx, func(tx *tokenTransaction) error {
		tx.saveToken(accessAuthorizeKey(signature), accessAuthorizeRequestKey(request.GetID()),
			signature, data, accessTokenTTL)
		return nil
	})
}

func (s *Storage) GetAccessTokenSession(
	ctx context.Context,
	signature string,
	session fosite.Session,
) (fosite.Requester, error) {
	key := accessAuthorizeKey(signature)

	data, err := s.redisClient.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, fosite.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get access token session: %w", err)
	}

	request := &fosite.Request{
		Client:  &fosite.DefaultClient{},
		Session: session,
	}

	if err := json.Unmarshal(data, request); err != nil {
		return nil, fmt.Errorf("unmarshal access token session: %w", err)
	}

	return request, nil
}

func (s *Storage) DeleteAccessTokenSession(
	ctx context.Context,
	signature string,
) error {
	return s.withTokenTransaction(ctx, func(tx *tokenTransaction) error {
		tx.Deletes = append(tx.Deletes, accessAuthorizeKey(signature))
		return nil
	})
}

func (s *Storage) RevokeAccessToken(
	ctx context.Context,
	requestID string,
) error {
	return s.withTokenTransaction(ctx, func(tx *tokenTransaction) error {
		indexKey := accessAuthorizeRequestKey(requestID)
		signatures, err := s.tokenSignatures(ctx, tx, indexKey)
		if err != nil {
			return fmt.Errorf("revoke access tokens: %w", err)
		}
		for _, signature := range signatures {
			tx.Deletes = append(tx.Deletes, accessAuthorizeKey(signature))
		}
		tx.Deletes = append(tx.Deletes, indexKey)
		return nil
	})
}

func (s *Storage) CreateRefreshTokenSession(
	ctx context.Context,
	signature string,
	accessSignature string,
	request fosite.Requester,
) error {
	stored := RefreshTokenSession{
		Request:         request,
		AccessSignature: accessSignature,
		Active:          true,
	}

	data, err := json.Marshal(stored)
	if err != nil {
		return fmt.Errorf("marshal refresh token session: %w", err)
	}

	return s.withTokenTransaction(ctx, func(tx *tokenTransaction) error {
		tx.saveToken(refreshAuthorizeKey(signature), refreshAuthorizeRequestKey(request.GetID()),
			signature, data, refreshTokenTTL)
		return nil
	})
}

func (s *Storage) GetRefreshTokenSession(
	ctx context.Context,
	signature string,
	session fosite.Session,
) (fosite.Requester, error) {
	key := refreshAuthorizeKey(signature)

	data, err := s.redisClient.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, fosite.ErrNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get refresh token session: %w", err)
	}

	stored := RefreshTokenSession{
		Request: &fosite.Request{
			Client:  &fosite.DefaultClient{},
			Session: session,
		},
	}

	if err := json.Unmarshal(data, &stored); err != nil {
		return nil, fmt.Errorf("unmarshal authorize refresh token session: %w", err)
	}

	if !stored.Active {
		return stored.Request, fosite.ErrInactiveToken
	}

	return stored.Request, nil
}

func (s *Storage) DeleteRefreshTokenSession(
	ctx context.Context,
	signature string,
) error {
	return s.withTokenTransaction(ctx, func(tx *tokenTransaction) error {
		tx.Deletes = append(tx.Deletes, refreshAuthorizeKey(signature))
		return nil
	})
}

func (s *Storage) RotateRefreshToken(
	ctx context.Context,
	requestID string,
	refreshTokenSignature string,
) error {
	return s.withTokenTransaction(ctx, func(tx *tokenTransaction) error {
		stored, err := s.deactivateToken(ctx, tx, refreshAuthorizeKey(refreshTokenSignature), fosite.ErrInactiveToken)
		if err != nil {
			return fmt.Errorf("rotate refresh token: %w", err)
		}
		tx.Deletes = append(tx.Deletes, accessAuthorizeKey(stored.AccessSignature))
		return nil
	})
}

func (s *Storage) RevokeRefreshToken(
	ctx context.Context,
	requestID string,
) error {
	return s.withTokenTransaction(ctx, func(tx *tokenTransaction) error {
		signatures, err := s.tokenSignatures(ctx, tx, refreshAuthorizeRequestKey(requestID))
		if err != nil {
			return fmt.Errorf("revoke refresh tokens: %w", err)
		}
		for _, signature := range signatures {
			_, err := s.deactivateToken(ctx, tx, refreshAuthorizeKey(signature), nil)
			if err != nil && !errors.Is(err, fosite.ErrNotFound) {
				return fmt.Errorf("revoke refresh token: %w", err)
			}
		}
		return nil
	})
}

func (s *Storage) ClientAssertionJWTValid(
	ctx context.Context,
	jti string,
) error {
	return errors.New("JWT client authentication not supported")
}

func (s *Storage) SetClientAssertionJWT(
	ctx context.Context,
	jti string,
	exp time.Time,
) error {
	return errors.New("JWT client authentication not supported")
}

func codeAuthorizeKey(signature string) string {
	return "oauth:code:" + signature
}

func pkeAuthorizeKey(signature string) string {
	return "oauth:pkce:" + signature
}

func accessAuthorizeKey(signature string) string {
	return "oauth:access:" + signature
}

func accessAuthorizeRequestKey(requestID string) string {
	return "oauth:request:access:" + requestID
}

func refreshAuthorizeKey(signature string) string {
	return "oauth:refresh:" + signature
}

func refreshAuthorizeRequestKey(requestID string) string {
	return "oauth:request:refresh:" + requestID
}

var _ fosite.Storage = (*Storage)(nil)
