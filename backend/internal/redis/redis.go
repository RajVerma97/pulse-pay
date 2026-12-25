package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/config"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

type RedisCache struct {
	client *redis.Client
	group  singleflight.Group // shares one load between concurrent misses
}

func NewRedisCache(ctx context.Context, cfg config.RedisConfig) (*RedisCache, error) {
	client := redis.NewClient(&redis.Options{Addr: cfg.Addr(), DB: cfg.DB, PoolSize: 10})
	if err := client.Ping(ctx).Err(); err != nil {
		client.Close()
		return nil, fmt.Errorf("connect to redis: %w", err)
	}
	return &RedisCache{client: client}, nil
}

// Get reports whether the key was found and decoded into dest
func (c *RedisCache) Get(ctx context.Context, key string, dest any) (bool, error) {
	b, err := c.client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return false, nil // a miss, not a failure
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, dest); err != nil {
		return false, err
	}
	return true, nil
}

// Set stores value as JSON with an expiry
func (c *RedisCache) Set(ctx context.Context, key string, value any, ttl time.Duration) error {
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, key, b, ttl).Err()
}

func (c *RedisCache) Ping(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}

func (c *RedisCache) Close() error {
	return c.client.Close()
}

// Remember returns the cached value, or loads it once and caches it.
// It's a function because Go methods (before 1.27) can't have type parameters.
func Remember[T any](ctx context.Context, c *RedisCache, key string,
	ttl time.Duration, load func(context.Context) (T, error)) (T, error) {

	var out T
	if found, err := c.Get(ctx, key, &out); err == nil && found {
		return out, nil
	}

	v, err, _ := c.group.Do(key, func() (any, error) {
		// one caller leaving must not cancel the others
		shared, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()

		val, err := load(shared)
		if err != nil {
			return nil, err
		}
		_ = c.Set(shared, key, val, ttl) // a cache failure isn't fatal
		return val, nil
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return v.(T), nil
}
