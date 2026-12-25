package payouts

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct{}

func (Repo) CreateBatch(ctx context.Context, tx pgx.Tx, tenantID, path string) (id int64, err error) {
	err = tx.QueryRow(ctx, `INSERT INTO payout_batches (tenant_id, file_path)
		VALUES ($1, $2) RETURNING id`, tenantID, path).Scan(&id)
	return id, err
}

func (Repo) GetBatch(ctx context.Context, db *pgxpool.Pool, tenant string, id int64) (b BatchProgress, err error) {
	err = db.QueryRow(ctx, `SELECT id, status, rows_processed, error_count
		FROM payout_batches WHERE id = $1 AND tenant_id = $2`, id, tenant).
		Scan(&b.ID, &b.Status, &b.RowsProcessed, &b.ErrorCount)
	return b, err
}

func (Repo) BatchErrors(ctx context.Context, db *pgxpool.Pool, id int64) (pgx.Rows, error) {
	return db.Query(ctx, `SELECT row_number::text, raw_row, reason
		FROM payout_errors WHERE batch_id = $1 ORDER BY row_number`, id)
}

func (Repo) ListPayouts(ctx context.Context, db *pgxpool.Pool, tenant string, after int64, limit int) ([]PayoutItem, error) {
	rows, err := db.Query(ctx, `SELECT id, external_ref, recipient_account_id, amount_cents, status
		FROM payouts WHERE tenant_id = $1 AND id > $2 ORDER BY id LIMIT $3`, tenant, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PayoutItem])
}
