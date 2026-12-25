package analytics

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct{}

func (Repo) Summary(ctx context.Context, db *pgxpool.Pool, tenant string) (s Summary, err error) {
	err = db.QueryRow(ctx, `SELECT
			COALESCE(SUM(amount_cents) FILTER (WHERE status = 'SETTLED'), 0)::bigint,
			COALESCE(COUNT(*) FILTER (WHERE status = 'FAILED')::float8
				/ NULLIF(COUNT(*) FILTER (WHERE status IN ('SETTLED', 'FAILED')), 0), 0)
		FROM payouts
		WHERE tenant_id = $1 AND settled_at >= now() - interval '24 hours'`, tenant).
		Scan(&s.TotalVolume, &s.FailureRate)
	if err != nil {
		return s, fmt.Errorf("query analytics summary: %w", err)
	}
	return s, nil
}

func (Repo) TopRecipients(ctx context.Context, db *pgxpool.Pool, tenant string) ([]Recipient, error) {
	rows, err := db.Query(ctx, `SELECT recipient_account_id, SUM(amount_cents)::bigint AS total
		FROM payouts
		WHERE tenant_id = $1 AND status = 'SETTLED' AND settled_at >= now() - interval '24 hours'
		GROUP BY recipient_account_id
		ORDER BY total DESC, recipient_account_id
		LIMIT 10`, tenant)
	if err != nil {
		return nil, fmt.Errorf("query top recipients: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Recipient])
	if err != nil {
		return nil, fmt.Errorf("collect top recipients: %w", err)
	}
	return items, nil
}
