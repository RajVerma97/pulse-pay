-- +goose Up
ALTER TABLE payouts ADD COLUMN settled_at TIMESTAMPTZ;

UPDATE payouts
SET settled_at = created_at
WHERE status IN ('SETTLED', 'FAILED') AND settled_at IS NULL;

-- Analytics windows are based on when a payout actually settled/failed.
CREATE INDEX payouts_tenant_settled_at_idx ON payouts (tenant_id, settled_at)
    WHERE settled_at IS NOT NULL;

CREATE INDEX payouts_tenant_settled_recipient_idx ON payouts (tenant_id, settled_at)
    INCLUDE (recipient_account_id, amount_cents)
    WHERE status = 'SETTLED';

-- Webhook events list is ordered by (tenant_id, status optional, id DESC).
CREATE INDEX webhook_events_tenant_id_idx ON webhook_events (tenant_id, id DESC);
CREATE INDEX webhook_events_tenant_status_id_idx ON webhook_events (tenant_id, status, id DESC);

-- Per-payout ordering checks (oldest pending / newest overall).
CREATE INDEX webhook_events_payout_id_idx ON webhook_events (payout_id, id);

-- +goose Down
DROP INDEX webhook_events_payout_id_idx;
DROP INDEX webhook_events_tenant_status_id_idx;
DROP INDEX webhook_events_tenant_id_idx;
DROP INDEX payouts_tenant_settled_recipient_idx;
DROP INDEX payouts_tenant_settled_at_idx;
ALTER TABLE payouts DROP COLUMN settled_at;
