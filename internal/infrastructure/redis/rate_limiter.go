package redis

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"
)

const slidingWindowLua = `
local key = KEYS[1]
local now = tonumber(ARGV[1])
local window = tonumber(ARGV[2])
local limit = tonumber(ARGV[3])
local request_id = ARGV[4]

local window_start = now - window

redis.call("ZREMRANGEBYSCORE", key, "-inf", window_start)

local current_requests = redis.call("ZCARD", key)

if current_requests >= limit then
    return 0
end

redis.call("ZADD", key, now, request_id)
redis.call("EXPIRE", key, window)

return 1
`

func NewClient(ctx context.Context, redisURL string) (*goredis.Client, error) {
	opts, err := goredis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}
	client := goredis.NewClient(opts)
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return client, nil
}

type RateLimiter struct {
	client *goredis.Client
	script *goredis.Script
	logger *slog.Logger
}

func NewRateLimiter(client *goredis.Client, logger *slog.Logger) *RateLimiter {
	return &RateLimiter{
		client: client,
		script: goredis.NewScript(slidingWindowLua),
		logger: logger,
	}
}

func (r *RateLimiter) Allow(ctx context.Context, key string, limit, windowSec int) (bool, error) {
	if limit <= 0 || r.client == nil {
		return true, nil
	}
	if windowSec <= 0 {
		return false, fmt.Errorf("window must be greater than zero")
	}

	now := float64(time.Now().UnixNano()) / 1e9
	reqID := uuid.NewString()

	res, err := r.script.Run(ctx, r.client, []string{"rate_limit:" + key}, now, windowSec, limit, reqID).Int()
	if err != nil {
		if r.logger != nil {
			r.logger.Error("failed to check rate limit", slog.String("key", key), slog.Any("error", err))
		}
		return true, nil // fail-open like Python implementation
	}
	return res == 1, nil
}
