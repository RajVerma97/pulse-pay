package bootstrap

import (
	"context"

	"github.com/RajVerma97/pulse-pay/internal/db"
)

func (a *App) initDB(ctx context.Context) error {
	pool, err := db.NewPostgres(ctx, a.Config.Database)
	if err != nil {
		return err
	}
	a.DB = pool
	return db.Migrate(ctx, pool)
}
