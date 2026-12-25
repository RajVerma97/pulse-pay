package ingest

import (
	"context"
	"fmt"
	"strings"

	"github.com/RajVerma97/pulse-pay/internal/payouts"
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

// NextBatch includes INGESTING, so a crashed batch is picked up again.
func (Repo) NextBatch(ctx context.Context, db *pgxpool.Pool) (j Job, err error) {
	err = db.QueryRow(ctx, `SELECT id, tenant_id, file_path, rows_processed
		FROM payout_batches WHERE status IN ($1, $2)
		ORDER BY id LIMIT 1`, payouts.BatchPending, payouts.BatchIngesting).
		Scan(&j.ID, &j.Tenant, &j.Path, &j.Done)
	if err != nil {
		return j, err
	}
	return j, nil
}

func (Repo) SetStatus(ctx context.Context, db *pgxpool.Pool, id int64, status payouts.BatchStatus) error {
	if _, err := db.Exec(ctx, `UPDATE payout_batches SET status = $1 WHERE id = $2`, status, id); err != nil {
		return fmt.Errorf("set batch %d status %s: %w", id, status, err)
	}
	return nil
}

// QueuePayout saves a row. A brand new payout also gets a CREATED event.
func (Repo) QueuePayout(b *pgx.Batch, job Job, r Row) {
	b.Queue(`WITH saved AS (
			INSERT INTO payouts (tenant_id, batch_id, external_ref,
				recipient_account_id, amount_cents, source_updated_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (tenant_id, external_ref) DO UPDATE SET
				batch_id = EXCLUDED.batch_id,
				recipient_account_id = EXCLUDED.recipient_account_id,
				amount_cents = EXCLUDED.amount_cents,
				source_updated_at = EXCLUDED.source_updated_at
			WHERE payouts.status = $7
				AND EXCLUDED.source_updated_at > payouts.source_updated_at
			RETURNING id, tenant_id, external_ref, (xmax = 0) AS inserted
		)
		INSERT INTO webhook_events (tenant_id, payout_id, payload)
		SELECT tenant_id, id, jsonb_build_object('payout_id', id,
			'external_ref', external_ref, 'status', $7::text, 'reason', '',
			'occurred_at', now())
		FROM saved WHERE inserted`,
		job.Tenant, job.ID, r.ExternalRef, r.Recipient, r.Amount, r.UpdatedAt, payouts.PayoutCreated)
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
	if err != nil {
		return fmt.Errorf("save batch progress: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrProgressChanged
	}
	return nil
}
