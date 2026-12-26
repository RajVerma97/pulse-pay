package analytics

import (
	"context"
	"time"

	"github.com/RajVerma97/pulse-pay/internal/redis"
	"github.com/RajVerma97/pulse-pay/internal/tenancy"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Recipient struct {
	ID    string `json:"recipient_account_id"`
	Total int64  `json:"total_cents"`
}

type Summary struct {
	TotalVolume   int64       `json:"total_volume_cents"`
	FailureRate   float64     `json:"failure_rate"`
	TopRecipients []Recipient `json:"top_recipients"`
}

type Service struct {
	db    *pgxpool.Pool
	cache *redis.RedisCache
	ttl   time.Duration
	repo  Repo
}

func NewService(db *pgxpool.Pool, cache *redis.RedisCache, ttl time.Duration) *Service {
	return &Service{db: db, cache: cache, ttl: ttl}
}

func (s *Service) Get(ctx context.Context, tenant string, refresh bool) (Summary, error) {
	exists, err := tenancy.Exists(ctx, s.db, tenant)
	if err != nil {
		return Summary{}, err
	}
	if !exists {
		return Summary{}, tenancy.ErrNotFound
	}
	key := "analytics:" + tenant
	load := func(ctx context.Context) (Summary, error) {
		sum, err := s.repo.Summary(ctx, s.db, tenant)
		if err != nil {
			return sum, err
		}
		sum.TopRecipients, err = s.repo.TopRecipients(ctx, s.db, tenant)
		return sum, err
	}
	if !refresh {
		return redis.Remember(ctx, s.cache, key, s.ttl, load)
	}

	sum, err := load(ctx)
	if err != nil {
		return sum, err
	}
	_ = s.cache.Set(ctx, key, sum, s.ttl) // a cache failure isn't fatal
	return sum, nil
}
