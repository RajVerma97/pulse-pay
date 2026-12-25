package payouts

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct{}

func (Repo) CreateBatch(ctx context.Context, tx pgx.Tx, tenantID, path string) (id int64, err error) {
	err = tx.QueryRow(ctx, `INSERT INTO payout_batches (tenant_id, file_path)
		VALUES ($1, $2) RETURNING id`, tenantID, path).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("insert payout batch: %w", err)
	}
	return id, nil
}

func (Repo) TenantExists(ctx context.Context, db *pgxpool.Pool, tenant string) (bool, error) {
	var exists bool
	if err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id = $1)`, tenant).Scan(&exists); err != nil {
		return false, fmt.Errorf("check tenant: %w", err)
	}
	return exists, nil
}

func (Repo) TenantExistsTx(ctx context.Context, tx pgx.Tx, tenant string) (bool, error) {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id = $1)`, tenant).Scan(&exists); err != nil {
		return false, fmt.Errorf("check tenant: %w", err)
	}
	return exists, nil
}

func (Repo) GetBatch(ctx context.Context, db *pgxpool.Pool, tenant string, id int64) (b BatchProgress, err error) {
	err = db.QueryRow(ctx, `SELECT id, status, rows_processed, error_count
		FROM payout_batches WHERE id = $1 AND tenant_id = $2`, id, tenant).
		Scan(&b.ID, &b.Status, &b.RowsProcessed, &b.ErrorCount)
	if err != nil {
		return b, fmt.Errorf("get payout batch: %w", err)
	}
	return b, nil
}

func (Repo) BatchErrors(ctx context.Context, db *pgxpool.Pool, id int64) (pgx.Rows, error) {
	rows, err := db.Query(ctx, `SELECT row_number::text, raw_row, reason
		FROM payout_errors WHERE batch_id = $1 ORDER BY row_number`, id)
	if err != nil {
		return nil, fmt.Errorf("list payout batch errors: %w", err)
	}
	return rows, nil
}

func (Repo) ListPayouts(ctx context.Context, db *pgxpool.Pool, tenant string, after int64, limit int) ([]PayoutItem, error) {
	rows, err := db.Query(ctx, `SELECT id, external_ref, recipient_account_id, amount_cents, status
		FROM payouts WHERE tenant_id = $1 AND id > $2 ORDER BY id LIMIT $3`, tenant, after, limit)
	if err != nil {
		return nil, fmt.Errorf("list payouts: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[PayoutItem])
	if err != nil {
		return nil, fmt.Errorf("collect payouts: %w", err)
	}
	return items, nil
}
