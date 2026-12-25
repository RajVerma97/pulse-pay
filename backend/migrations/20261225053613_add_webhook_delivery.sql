-- +goose Up
CREATE TABLE webhook_endpoints (
    tenant_id TEXT PRIMARY KEY REFERENCES accounts(id),
    url       TEXT NOT NULL,
    secret    TEXT NOT NULL
);

ALTER TABLE webhook_events
    ADD COLUMN status TEXT NOT NULL DEFAULT 'PENDING'
        CHECK (status IN ('PENDING', 'DELIVERED', 'FAILED')),
    ADD COLUMN attempts        INT NOT NULL DEFAULT 0,
    ADD COLUMN next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN last_error      TEXT NOT NULL DEFAULT '',
    ADD COLUMN latency_ms      INT;

CREATE INDEX webhook_events_due_idx ON webhook_events (tenant_id, next_attempt_at)
    WHERE status = 'PENDING';

-- +goose Down
DROP INDEX webhook_events_due_idx;
ALTER TABLE webhook_events DROP COLUMN status, DROP COLUMN attempts,
    DROP COLUMN next_attempt_at, DROP COLUMN last_error, DROP COLUMN latency_ms;
DROP TABLE webhook_endpoints;