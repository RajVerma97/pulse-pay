package bootstrap

import (
	"context"

	"github.com/RajVerma97/pulse-pay/internal/redis"
)

func (a *App) initRedis(ctx context.Context) error {
	c, err := redis.NewRedisCache(ctx, a.Config.Redis)
	if err != nil {
		return err
	}
	a.Redis = c
	return nil
}
