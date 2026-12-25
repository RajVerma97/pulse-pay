package webhooks

import (
	"context"
	"encoding/json"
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

// EventView is an event as the API returns it.
type EventView struct {
	ID        int64           `json:"id"`
	Payload   json.RawMessage `json:"payload"`
	Status    Status          `json:"status"`
	Attempts  int             `json:"attempts"`
	LastError string          `json:"last_error"`
	LatencyMS *int            `json:"latency_ms"`
}

// List returns a tenant's latest events. An empty status means all of them.
func (Repo) List(ctx context.Context, db *pgxpool.Pool, tenant, status string) ([]EventView, error) {
	rows, err := db.Query(ctx, `SELECT id, payload, status, attempts, last_error, latency_ms
		FROM webhook_events WHERE tenant_id = $1 AND ($2 = '' OR status = $2)
		ORDER BY id DESC LIMIT 100`, tenant, status)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[EventView])
}

// Replay queues a failed event again.
func (Repo) Replay(ctx context.Context, db *pgxpool.Pool, tenant string, id int64) (bool, error) {
	tag, err := db.Exec(ctx, `UPDATE webhook_events
		SET status = $1, attempts = 0, next_attempt_at = now(), last_error = ''
		WHERE id = $2 AND tenant_id = $3 AND status = $4`,
		StatusPending, id, tenant, StatusFailed)
	return tag.RowsAffected() == 1, err
}

// DueEndpoints returns tenants that have something to send now.
func (Repo) DueEndpoints(ctx context.Context, db *pgxpool.Pool) ([]Endpoint, error) {
	rows, err := db.Query(ctx, `SELECT tenant_id, url, secret FROM webhook_endpoints w
		WHERE EXISTS (SELECT 1 FROM webhook_events e WHERE e.tenant_id = w.tenant_id
			AND e.status = $1 AND e.next_attempt_at <= now())`, StatusPending)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Endpoint])
}

func (Repo) DueEvents(ctx context.Context, db *pgxpool.Pool, tenant string, limit int) ([]Event, error) {
	rows, err := db.Query(ctx, `SELECT id, payload, attempts FROM webhook_events
		WHERE tenant_id = $1 AND status = $2 AND next_attempt_at <= now()
		ORDER BY next_attempt_at, id LIMIT $3`, tenant, StatusPending, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
}

// CountPending returns the number of webhook events waiting for delivery.
func (Repo) CountPending(ctx context.Context, db *pgxpool.Pool) (int64, error) {
	var n int64
	err := db.QueryRow(ctx, `SELECT count(*) FROM webhook_events WHERE status = $1`, StatusPending).Scan(&n)
	return n, err
}

// SaveResult stores the outcome of a delivery attempt.
func (Repo) SaveResult(ctx context.Context, db *pgxpool.Pool, id int64, status Status,
	attempts int, delay time.Duration, lastError string, latency time.Duration) error {
	_, err := db.Exec(ctx, `UPDATE webhook_events SET status = $2, attempts = $3,
		next_attempt_at = now() + $4 * interval '1 second', last_error = $5, latency_ms = $6
		WHERE id = $1`, id, status, attempts, delay.Seconds(), lastError, latency.Milliseconds())
	return err
}
