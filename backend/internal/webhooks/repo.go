package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	ID         int64           `json:"id"`
	Payload    json.RawMessage `json:"payload"`
	Status     Status          `json:"status"`
	Attempts   int             `json:"attempts"`
	LastError  string          `json:"last_error"`
	LatencyMS  *int            `json:"latency_ms"`
	Superseded bool            `json:"superseded"`
}

// inOrderClause makes only the oldest still-pending event for a payout
// eligible, so CREATED is delivered before SETTLED and a retried older event
// cannot overtake a newer one. $1 must be the pending status; requires the
// outer query table to be aliased as e.
const inOrderClause = `
	AND NOT EXISTS (
		SELECT 1 FROM webhook_events older
		WHERE older.payout_id = e.payout_id
			AND older.id < e.id
			AND older.status = $1
	)`

// latestClause prevents replaying an event that has been superseded by a
// newer event for the same payout.
const latestClause = `
	AND NOT EXISTS (
		SELECT 1 FROM webhook_events newer
		WHERE newer.payout_id = e.payout_id AND newer.id > e.id
	)`

// List returns a page of a tenant's events, newest first. An empty status
// means all statuses; after is the exclusive keyset cursor for pagination.
func (Repo) List(ctx context.Context, db *pgxpool.Pool, tenant, status string, after int64, limit int) ([]EventView, error) {
	rows, err := db.Query(ctx, `SELECT e.id, e.payload, e.status, e.attempts, e.last_error, e.latency_ms,
			EXISTS (
				SELECT 1 FROM webhook_events newer
				WHERE newer.payout_id = e.payout_id AND newer.id > e.id
			) AS superseded
		FROM webhook_events e
		WHERE e.tenant_id = $1
			AND ($2 = '' OR e.status = $2)
			AND ($3 = 0 OR e.id < $3)
		ORDER BY e.id DESC LIMIT $4`, tenant, status, after, limit)
	if err != nil {
		return nil, fmt.Errorf("list webhook events: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[EventView])
	if err != nil {
		return nil, fmt.Errorf("collect webhook events: %w", err)
	}
	return items, nil
}

// Replay queues a failed event again, unless a newer event for the same
// payout has since superseded it.
func (Repo) Replay(ctx context.Context, db *pgxpool.Pool, tenant string, id int64) error {
	tag, err := db.Exec(ctx, `UPDATE webhook_events e
		SET status = $1, attempts = 0, next_attempt_at = now(), last_error = '', latency_ms = NULL
		WHERE e.id = $2 AND e.tenant_id = $3 AND e.status = $4`+latestClause,
		StatusPending, id, tenant, StatusFailed)
	if err != nil {
		return fmt.Errorf("replay webhook event %d: %w", id, err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}

	// The update was a no-op: explain why without treating a real event as
	// missing.
	var status Status
	var superseded bool
	err = db.QueryRow(ctx, `SELECT e.status,
		EXISTS (
			SELECT 1 FROM webhook_events newer
			WHERE newer.payout_id = e.payout_id AND newer.id > e.id
		)
		FROM webhook_events e
		WHERE e.id = $1 AND e.tenant_id = $2`, id, tenant).Scan(&status, &superseded)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrEventNotFound
	}
	if err != nil {
		return fmt.Errorf("inspect webhook event %d: %w", id, err)
	}
	if status != StatusFailed {
		return ErrEventNotFailed
	}
	if superseded {
		return ErrEventSuperseded
	}
	return ErrEventNotFound
}

// DueEndpoints returns tenants that have something to send now.
func (Repo) DueEndpoints(ctx context.Context, db *pgxpool.Pool) ([]Endpoint, error) {
	rows, err := db.Query(ctx, `SELECT w.tenant_id, w.url, w.secret FROM webhook_endpoints w
		WHERE EXISTS (
			SELECT 1 FROM webhook_events e
			WHERE e.tenant_id = w.tenant_id
				AND e.status = $1 AND e.next_attempt_at <= now()`+inOrderClause+`
		)`, StatusPending)
	if err != nil {
		return nil, fmt.Errorf("list due webhook tenants: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Endpoint])
	if err != nil {
		return nil, fmt.Errorf("collect due webhook tenants: %w", err)
	}
	return items, nil
}

func (Repo) DueEvents(ctx context.Context, db *pgxpool.Pool, tenant string, limit int) ([]Event, error) {
	rows, err := db.Query(ctx, `SELECT e.id, e.payload, e.attempts FROM webhook_events e
		WHERE e.tenant_id = $2 AND e.status = $1 AND e.next_attempt_at <= now()`+
		inOrderClause+`
		ORDER BY e.next_attempt_at, e.id LIMIT $3`, StatusPending, tenant, limit)
	if err != nil {
		return nil, fmt.Errorf("list due webhook events: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
	if err != nil {
		return nil, fmt.Errorf("collect due webhook events: %w", err)
	}
	return items, nil
}

// CountPending returns the number of webhook events waiting for delivery.
func (Repo) CountPending(ctx context.Context, db *pgxpool.Pool) (int64, error) {
	var n int64
	err := db.QueryRow(ctx, `SELECT count(*) FROM webhook_events WHERE status = $1`, StatusPending).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("count pending webhook events: %w", err)
	}
	return n, nil
}

// SaveResult stores the outcome of a delivery attempt.
func (Repo) SaveResult(ctx context.Context, db *pgxpool.Pool, id int64, status Status,
	attempts int, delay time.Duration, lastError string, latency time.Duration) error {
	_, err := db.Exec(ctx, `UPDATE webhook_events SET status = $2, attempts = $3,
		next_attempt_at = now() + $4 * interval '1 second', last_error = $5, latency_ms = $6
		WHERE id = $1`, id, status, attempts, delay.Seconds(), lastError, latency.Milliseconds())
	if err != nil {
		return fmt.Errorf("save webhook event %d result: %w", id, err)
	}
	return nil
}
