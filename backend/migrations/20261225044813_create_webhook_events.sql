-- +goose Up
CREATE TABLE webhook_events (
    id         BIGSERIAL PRIMARY KEY,
    tenant_id  TEXT NOT NULL REFERENCES accounts(id),
    payout_id  BIGINT NOT NULL REFERENCES payouts(id),
    payload    JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE webhook_events;