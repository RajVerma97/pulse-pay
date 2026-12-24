-- +goose Up
CREATE TABLE accounts (
    id            TEXT PRIMARY KEY,
    balance_cents BIGINT NOT NULL DEFAULT 0 CHECK (balance_cents >= 0),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE transfers (
    id           BIGSERIAL PRIMARY KEY,
    from_account TEXT NOT NULL REFERENCES accounts(id),
    to_account   TEXT NOT NULL REFERENCES accounts(id),
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (from_account <> to_account)
);

INSERT INTO accounts (id, balance_cents) VALUES
    ('foodfast', 50000000),
    ('shopkart', 80000000),
    ('platform_fee_escrow', 0);

-- +goose Down
DROP TABLE transfers;
DROP TABLE accounts;