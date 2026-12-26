-- +goose Up
ALTER TABLE payouts ADD COLUMN reason TEXT NOT NULL DEFAULT '';

-- Backfill failure reasons from the settlement webhook payload where possible.
UPDATE payouts p
SET reason = COALESCE((
    SELECT w.payload->>'reason'
    FROM webhook_events w
    WHERE w.payout_id = p.id
      AND w.payload->>'status' = 'FAILED'
    ORDER BY w.id DESC
    LIMIT 1
), '')
WHERE p.status = 'FAILED';

-- +goose Down
ALTER TABLE payouts DROP COLUMN reason;
