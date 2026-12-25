-- +goose Up
-- Demo recipients used by cmd/generate-payouts.
INSERT INTO accounts (id, balance_cents) VALUES
    ('alice', 10000000),
    ('bob',   10000000)
ON CONFLICT (id) DO NOTHING;

-- +goose Down
DELETE FROM accounts WHERE id IN ('alice', 'bob');
