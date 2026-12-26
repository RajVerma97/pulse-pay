#!/usr/bin/env bash
# Requires the stack to be running and otherwise idle. Moves test money.
set -euo pipefail
API=${API:-http://localhost:8080}
run=$(date +%s)
tmp=$(mktemp -d)
header="external_ref,recipient_account_id,amount_cents,updated_at"

sql()   { docker compose exec -T postgres psql -U postgres -d pulsepay -tAc "$1"; }
check() { if [ "$2" = "$3" ]; then echo "PASS $1"; else echo "FAIL $1: got $2, want $3"; exit 1; fi; }
send() { # key from to [amount]
  curl -s -w " %{http_code}\n" -X POST "$API/transfers" \
    -H "Content-Type: application/json" -H "Idempotency-Key: $1" \
    -d "{\"from_account\":\"$2\",\"to_account\":\"$3\",\"amount_cents\":${4:-100}}"
}
code()    { send "$@" | awk '{print $NF}'; }
total()   { sql "SELECT SUM(balance_cents) FROM accounts"; }
balance() { sql "SELECT balance_cents FROM accounts WHERE id = '$1'"; }
upload() { # key file [tenant]
  curl -sf -X POST "$API/tenants/${3:-foodfast}/payout-batches" \
    -H "Idempotency-Key: $1" -F "file=@$2" | sed 's/.*"id":\([0-9]*\).*/\1/'
}
wait_for() { # query want
  for i in {1..600}; do [ "$(sql "$1")" = "$2" ] && return; sleep 1; done
  echo "FAIL timed out: $1"; exit 1
}
crash() { echo "killing worker: $1"; docker compose kill worker; docker compose up -d worker; }
mode() { # tenant mode
  curl -sf -o /dev/null -X PUT "$API/mock-webhook/$1/mode" \
    -H "Content-Type: application/json" -d "{\"mode\":\"$2\"}"
}
trap 'mode foodfast ok || true; rm -rf "$tmp"' EXIT
before=$(total)

# 1. One key, 20 concurrent requests, one transfer
for i in {1..20}; do send "idem-$run" foodfast shopkart > "$tmp/i$i" & done; wait
check "same response for one key" "$(cat "$tmp"/i* | sort -u | wc -l | tr -d ' ')" 1
check "request succeeded" "$(awk '{print $NF}' "$tmp/i1")" 201

# 2. 50 opposing transfers
for i in {1..25}; do
  send "a-$run-$i" foodfast shopkart > "$tmp/a$i" &
  send "b-$run-$i" shopkart foodfast > "$tmp/b$i" &
done; wait
check "opposing transfers" "$(cat "$tmp"/a* "$tmp"/b* | grep -c ' 201$')" 50

# 3. Conflicts and overdrafts
check "changed payload" "$(code "idem-$run" foodfast shopkart 200)" 409
check "overdraft rejected" "$(code "big-$run" foodfast shopkart 999999999999)" 422

# 4. An older row must not overwrite a newer one
for v in "new 500 2026-02-01" "old 900 2026-01-01"; do
  read -r name amt day <<< "$v"
  printf '%s\ns%s,shopkart,%s,%sT00:00:00Z\n' $header $run $amt $day > "$tmp/$name.csv"
  id=$(upload "$name-$run" "$tmp/$name.csv")
  wait_for "SELECT status FROM payout_batches WHERE id = $id" COMPLETED
done
check "stale row ignored" "$(sql "SELECT amount_cents FROM payouts WHERE external_ref = 's$run'")" 500
wait_for "SELECT COUNT(*) FROM payouts WHERE status = 'CREATED'" 0

# 5. Kill the worker during ingestion, then during settlement
rows=50000
awk -v n=$rows -v r=$run -v h=$header 'BEGIN{ print h
  for(i=1;i<=n;i++) printf "v%s-%d,shopkart,100,2026-01-01T00:00:00Z\n", r, i }' > "$tmp/batch.csv"
sender=$(balance foodfast)
fees=$(balance platform_fee_escrow)
id=$(upload "batch-$run" "$tmp/batch.csv")
mine="FROM payouts WHERE external_ref LIKE 'v$run-%'"
progress() { sql "SELECT rows_processed FROM payout_batches WHERE id = $id"; }
settled()  { sql "SELECT COUNT(*) $mine AND status = 'SETTLED'"; }

while [ "$(progress)" -eq 0 ]; do sleep 0.2; done
crash "ingestion at $(progress) of $rows rows"
wait_for "SELECT status FROM payout_batches WHERE id = $id" COMPLETED

while [ "$(settled)" -eq 0 ]; do sleep 0.2; done
crash "settlement at $(settled) of $rows payouts"
wait_for "SELECT COUNT(*) $mine AND status = 'CREATED'" 0

check "all settled" "$(settled)" $rows
check "sender debited once" "$((sender - $(balance foodfast)))" $((rows * 100))
check "1% fee collected" "$(($(balance platform_fee_escrow) - fees))" $rows
check "two events per payout" \
  "$(sql "SELECT COUNT(*) FROM webhook_events WHERE payout_id IN (SELECT id $mine)")" $((rows * 2))
check "no negative balances" "$(sql "SELECT COUNT(*) FROM accounts WHERE balance_cents < 0")" 0
check "total balance unchanged" "$(total)" "$before"

# Let the 50,000-payout backlog finish delivering before the isolation test.
wait_for "SELECT COUNT(*) FROM webhook_events WHERE payout_id IN (SELECT id $mine) AND status <> 'DELIVERED'" 0

# 6. A slow tenant must not delay a healthy one
mode foodfast delay
mode shopkart ok
since=$(sql "SELECT now()")
for pair in "foodfast shopkart" "shopkart foodfast"; do
  read -r tenant to <<< "$pair"
  { echo "$header"
    for i in {1..5}; do echo "w$run-$tenant-$i,$to,100,2026-01-01T00:00:00Z"; done
  } > "$tmp/$tenant.csv"
  upload "w-$run-$tenant" "$tmp/$tenant.csv" "$tenant" > /dev/null
done

healthy() {
  sql "SELECT COUNT(*) FROM webhook_events WHERE status = 'DELIVERED' AND payout_id IN
    (SELECT id FROM payouts WHERE external_ref LIKE 'w$run-shopkart-%')"
}
deadline=$((SECONDS + 15))
while [ "$(healthy)" -lt 10 ] && [ $SECONDS -lt $deadline ]; do sleep 1; done
check "healthy tenant delivered within 15s" "$(healthy)" 10
wait_for "SELECT COUNT(*) > 0 FROM webhook_events WHERE tenant_id = 'foodfast'
  AND latency_ms >= 4000 AND next_attempt_at > '$since'" t
echo "PASS slow tenant timed out without blocking the healthy one"