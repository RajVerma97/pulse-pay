#!/usr/bin/env bash
# Wipes all dev data (payouts, batches, transfers, webhook events, idempotency
# keys and uploaded files) and restores the seeded account balances. Restarts
# api/worker so in-memory mock webhook modes return to 200 OK.
set -euo pipefail
cd "$(dirname "$0")/.."

restore_services() {
  docker compose start api worker >/dev/null 2>&1 || true
}
trap restore_services EXIT

echo "Stopping api and worker..."
docker compose stop worker api >/dev/null

echo "Truncating data tables and restoring seeded balances..."
docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -q -U postgres -d pulsepay <<'SQL'
TRUNCATE TABLE
  webhook_events,
  payout_errors,
  payouts,
  payout_batches,
  transfers,
  idempotency_keys
  RESTART IDENTITY;

UPDATE accounts SET balance_cents = CASE id
  WHEN 'foodfast' THEN 50000000
  WHEN 'shopkart' THEN 80000000
  WHEN 'alice'     THEN 10000000
  WHEN 'bob'       THEN 10000000
  ELSE 0
END;
SQL

echo "Clearing uploaded files..."
docker compose start api >/dev/null
docker compose exec -T api sh -c 'rm -f /data/uploads/*' || true
docker compose start worker >/dev/null

echo "Reset complete:"
docker compose exec -T postgres psql -q -U postgres -d pulsepay -c \
  "SELECT id, balance_cents FROM accounts ORDER BY id;"
