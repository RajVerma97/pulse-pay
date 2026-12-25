-- +goose Up
CREATE TABLE payout_batches (
    id             BIGSERIAL PRIMARY KEY,
    tenant_id      TEXT NOT NULL REFERENCES accounts(id),
    file_path      TEXT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'PENDING'
                   CHECK (status IN ('PENDING', 'INGESTING', 'COMPLETED', 'FAILED')),
    rows_processed INT NOT NULL DEFAULT 0,
    error_count    INT NOT NULL DEFAULT 0,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE payouts (
    id                   BIGSERIAL PRIMARY KEY,
    tenant_id            TEXT NOT NULL REFERENCES accounts(id),
    batch_id             BIGINT NOT NULL REFERENCES payout_batches(id),
    external_ref         TEXT NOT NULL,
    -- No foreign key: an unknown recipient fails that payout, not the whole chunk.
    recipient_account_id TEXT NOT NULL,
    amount_cents         BIGINT NOT NULL CHECK (amount_cents > 0),
    source_updated_at    TIMESTAMPTZ NOT NULL,
    status               TEXT NOT NULL DEFAULT 'CREATED'
                         CHECK (status IN ('CREATED', 'SETTLED', 'FAILED')),
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- A re-uploaded external_ref can't create a second payout.
    UNIQUE (tenant_id, external_ref)
);

CREATE INDEX payouts_pending_idx ON payouts (id) WHERE status = 'CREATED';
CREATE INDEX payouts_tenant_page_idx ON payouts (tenant_id, id);

CREATE TABLE payout_errors (
    batch_id   BIGINT NOT NULL REFERENCES payout_batches(id),
    row_number INT NOT NULL,
    raw_row    TEXT NOT NULL,
    reason     TEXT NOT NULL,
    PRIMARY KEY (batch_id, row_number)
);

-- +goose Down
DROP TABLE payout_errors;
DROP TABLE payouts;
DROP TABLE payout_batches;