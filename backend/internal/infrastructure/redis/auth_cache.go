package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

const defaultAuthCacheTTL = 15 * time.Minute

type AuthCache struct {
	client *goredis.Client
	logger *slog.Logger
}

func NewAuthCache(client *goredis.Client, logger *slog.Logger) *AuthCache {
	return &AuthCache{client: client, logger: logger}
}

func (c *AuthCache) GetEmployee(ctx context.Context, id uuid.UUID) (*domain.AuthenticatedEmployee, error) {
	if c == nil || c.client == nil {
		return nil, nil
	}
	key := fmt.Sprintf("employee:%s", id)
	raw, err := c.client.Get(ctx, key).Bytes()
	if err != nil {
		if !errors.Is(err, goredis.Nil) && c.logger != nil {
			c.logger.Warn("redis get employee failed", slog.String("id", id.String()), slog.Any("error", err))
		}
		return nil, nil
	}
	var emp domain.AuthenticatedEmployee
	if err := json.Unmarshal(raw, &emp); err != nil {
		if c.logger != nil {
			c.logger.Warn("dropping stale employee cache entry", slog.String("id", id.String()), slog.Any("error", err))
		}
		_ = c.DeleteEmployee(ctx, id)
		return nil, nil
	}
	return &emp, nil
}

func (c *AuthCache) SetEmployee(ctx context.Context, emp *domain.AuthenticatedEmployee, ttl time.Duration) error {
	if c == nil || c.client == nil || emp == nil {
		return nil
	}
	if ttl <= 0 {
		ttl = defaultAuthCacheTTL
	}
	raw, err := json.Marshal(emp)
	if err != nil {
		return err
	}
	if err := c.client.Set(ctx, fmt.Sprintf("employee:%s", emp.ID), raw, ttl).Err(); err != nil && c.logger != nil {
		c.logger.Warn("redis set employee failed", slog.String("id", emp.ID.String()), slog.Any("error", err))
	}
	return nil
}

func (c *AuthCache) DeleteEmployee(ctx context.Context, id uuid.UUID) error {
	if c == nil || c.client == nil {
		return nil
	}
	if err := c.client.Del(ctx, fmt.Sprintf("employee:%s", id)).Err(); err != nil && c.logger != nil {
		c.logger.Warn("redis delete employee failed", slog.String("id", id.String()), slog.Any("error", err))
	}
	return nil
}

func (c *AuthCache) GetClient(ctx context.Context, id uuid.UUID) (*domain.AuthenticatedClient, error) {
	if c == nil || c.client == nil {
		return nil, nil
	}
	key := fmt.Sprintf("user:%s", id)
	raw, err := c.client.Get(ctx, key).Bytes()
	if err != nil {
		if !errors.Is(err, goredis.Nil) && c.logger != nil {
			c.logger.Warn("redis get client failed", slog.String("id", id.String()), slog.Any("error", err))
		}
		return nil, nil
	}
	var cl domain.AuthenticatedClient
	if err := json.Unmarshal(raw, &cl); err != nil {
		if c.logger != nil {
			c.logger.Warn("dropping stale client cache entry", slog.String("id", id.String()), slog.Any("error", err))
		}
		_ = c.DeleteClient(ctx, id)
		return nil, nil
	}
	return &cl, nil
}

func (c *AuthCache) SetClient(ctx context.Context, cl *domain.AuthenticatedClient, ttl time.Duration) error {
	if c == nil || c.client == nil || cl == nil {
		return nil
	}
	if ttl <= 0 {
		ttl = defaultAuthCacheTTL
	}
	raw, err := json.Marshal(cl)
	if err != nil {
		return err
	}
	if err := c.client.Set(ctx, fmt.Sprintf("user:%s", cl.ID), raw, ttl).Err(); err != nil && c.logger != nil {
		c.logger.Warn("redis set client failed", slog.String("id", cl.ID.String()), slog.Any("error", err))
	}
	return nil
}

func (c *AuthCache) DeleteClient(ctx context.Context, id uuid.UUID) error {
	if c == nil || c.client == nil {
		return nil
	}
	if err := c.client.Del(ctx, fmt.Sprintf("user:%s", id)).Err(); err != nil && c.logger != nil {
		c.logger.Warn("redis delete client failed", slog.String("id", id.String()), slog.Any("error", err))
	}
	return nil
}

func (c *AuthCache) GetRefreshToken(ctx context.Context, userID uuid.UUID) (string, error) {
	if c == nil || c.client == nil {
		return "", nil
	}
	tok, err := c.client.Get(ctx, fmt.Sprintf("refresh_token:%s", userID)).Result()
	if err != nil {
		if !errors.Is(err, goredis.Nil) && c.logger != nil {
			c.logger.Warn("redis get refresh_token failed", slog.String("id", userID.String()), slog.Any("error", err))
		}
		return "", nil
	}
	return tok, nil
}

func (c *AuthCache) SetRefreshToken(ctx context.Context, userID uuid.UUID, token string, ttl time.Duration) error {
	if c == nil || c.client == nil {
		return nil
	}
	if err := c.client.Set(ctx, fmt.Sprintf("refresh_token:%s", userID), token, ttl).Err(); err != nil && c.logger != nil {
		c.logger.Warn("redis set refresh_token failed", slog.String("id", userID.String()), slog.Any("error", err))
	}
	return nil
}

func (c *AuthCache) DeleteRefreshToken(ctx context.Context, userID uuid.UUID) error {
	if c == nil || c.client == nil {
		return nil
	}
	if err := c.client.Del(ctx, fmt.Sprintf("refresh_token:%s", userID)).Err(); err != nil && c.logger != nil {
		c.logger.Warn("redis delete refresh_token failed", slog.String("id", userID.String()), slog.Any("error", err))
	}
	return nil
}
