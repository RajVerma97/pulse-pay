package webhooks

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct{}

type Endpoint struct {
	Tenant, URL, Secret string
}

type Event struct {
	ID       int64
	Payload  []byte
	Attempts int
}

// DueEndpoints returns tenants that have something to send now.
func (Repo) DueEndpoints(ctx context.Context, db *pgxpool.Pool) ([]Endpoint, error) {
	rows, err := db.Query(ctx, `SELECT tenant_id, url, secret FROM webhook_endpoints w
		WHERE EXISTS (SELECT 1 FROM webhook_events e WHERE e.tenant_id = w.tenant_id
			AND e.status = 'PENDING' AND e.next_attempt_at <= now())`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Endpoint])
}

func (Repo) DueEvents(ctx context.Context, db *pgxpool.Pool, tenant string, limit int) ([]Event, error) {
	rows, err := db.Query(ctx, `SELECT id, payload, attempts FROM webhook_events
		WHERE tenant_id = $1 AND status = 'PENDING' AND next_attempt_at <= now()
		ORDER BY next_attempt_at, id LIMIT $2`, tenant, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
}

func (Repo) SaveResult(ctx context.Context, db *pgxpool.Pool, id int64, status string,
	attempts int, delay time.Duration, lastError string, latency time.Duration) error {
	_, err := db.Exec(ctx, `UPDATE webhook_events SET status = $2, attempts = $3,
		next_attempt_at = now() + $4 * interval '1 second', last_error = $5, latency_ms = $6
		WHERE id = $1`, id, status, attempts, delay.Seconds(), lastError, latency.Milliseconds())
	return err
}