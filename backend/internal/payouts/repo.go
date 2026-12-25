package payouts

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type Repo struct{}

func (Repo) CreateBatch(ctx context.Context, tx pgx.Tx, tenantID, path string) (id int64, err error) {
	err = tx.QueryRow(ctx, `INSERT INTO payout_batches (tenant_id, file_path)
		VALUES ($1, $2) RETURNING id`, tenantID, path).Scan(&id)
	return id, err
}
