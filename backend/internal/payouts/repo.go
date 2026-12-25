package payouts

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct{}

// Job is a batch waiting to be ingested.
type Job struct {
	ID     int64
	Tenant string
	Path   string
	Done   int
}

func (Repo) CreateBatch(ctx context.Context, tx pgx.Tx, tenantID, path string) (id int64, err error) {
	err = tx.QueryRow(ctx, `INSERT INTO payout_batches (tenant_id, file_path)
		VALUES ($1, $2) RETURNING id`, tenantID, path).Scan(&id)
	return id, err
}

// NextBatch includes INGESTING, so a crashed batch is picked up again.
func (Repo) NextBatch(ctx context.Context, db *pgxpool.Pool) (j Job, err error) {
	err = db.QueryRow(ctx, `SELECT id, tenant_id, file_path, rows_processed
		FROM payout_batches WHERE status IN ($1, $2)
		ORDER BY id LIMIT 1`, BatchPending, BatchIngesting).
		Scan(&j.ID, &j.Tenant, &j.Path, &j.Done)
	return j, err
}

func (Repo) SetStatus(ctx context.Context, db *pgxpool.Pool, id int64, status BatchStatus) error {
	_, err := db.Exec(ctx, `UPDATE payout_batches SET status = $1 WHERE id = $2`, status, id)
	return err
}

// QueuePayout lets only a newer row change a payout, and only before it is paid.
func (Repo) QueuePayout(b *pgx.Batch, job Job, r Row) {
	b.Queue(`INSERT INTO payouts (tenant_id, batch_id, external_ref,
			recipient_account_id, amount_cents, source_updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (tenant_id, external_ref) DO UPDATE SET
			batch_id = EXCLUDED.batch_id,
			recipient_account_id = EXCLUDED.recipient_account_id,
			amount_cents = EXCLUDED.amount_cents,
			source_updated_at = EXCLUDED.source_updated_at
		WHERE payouts.status = $7
			AND EXCLUDED.source_updated_at > payouts.source_updated_at`,
		job.Tenant, job.ID, r.ExternalRef, r.Recipient, r.Amount, r.UpdatedAt, PayoutCreated)
}

func (Repo) QueueError(b *pgx.Batch, batchID int64, n int, raw, reason string) {
	// Postgres TEXT rejects invalid UTF-8 and NUL bytes.
	raw = strings.ReplaceAll(strings.ToValidUTF8(raw, "?"), "\x00", "")
	b.Queue(`INSERT INTO payout_errors (batch_id, row_number, raw_row, reason)
		VALUES ($1, $2, $3, $4)`, batchID, n, raw, reason)
}

func (Repo) SaveProgress(ctx context.Context, tx pgx.Tx, id int64, from, to, bad int) error {
	tag, err := tx.Exec(ctx, `UPDATE payout_batches
		SET rows_processed = $1, error_count = error_count + $2
		WHERE id = $3 AND rows_processed = $4`, to, bad, id, from)
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrProgressChanged
	}
	return err
}