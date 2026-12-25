package bootstrap

import (
	"context"
	"fmt"

	"github.com/RajVerma97/pulse-pay/internal/config"
	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/RajVerma97/pulse-pay/internal/redis"
	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	Config config.Config
	DB     *pgxpool.Pool
	Redis  *redis.RedisCache
}

func New(ctx context.Context) (*App, error) {
	app := &App{}
	app.initConfig()

	if err := initLogger(app.Config); err != nil {
		return nil, fmt.Errorf("init logger: %w", err)
	}

	if err := app.initDB(ctx); err != nil {
		return nil, fmt.Errorf("init database: %w", err)
	}

	if err := app.initRedis(ctx); err != nil {
		return nil, fmt.Errorf("init redis: %w", err)
	}

	return app, nil
}

func (a *App) Close() {
	a.DB.Close()
	logger.Sync()

	_ = a.Redis.Close()
}
