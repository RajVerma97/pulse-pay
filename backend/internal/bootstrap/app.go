package bootstrap

import (
	"context"
	"fmt"

	"github.com/RajVerma97/pulse-pay/internal/config"
	"github.com/RajVerma97/pulse-pay/internal/logger"
	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	Config config.Config
	DB     *pgxpool.Pool
}

func New(ctx context.Context) (*App, error) {
	if err := initLogger(); err != nil {
		return nil, fmt.Errorf("init logger: %w", err)
	}

	app := &App{}
	app.initConfig()

	if err := app.initDB(ctx); err != nil {
		return nil, fmt.Errorf("init database: %w", err)
	}

	return app, nil
}

func (a *App) Close() {
	a.DB.Close()
	logger.Sync()
}