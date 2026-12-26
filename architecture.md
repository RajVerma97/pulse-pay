# PulsePay Architecture

A Go API and a single Go worker share PostgreSQL as the source of truth and
work queue; Redis caches analytics; a React SPA is served by nginx, which also
proxies `/api/*` to the API.

## Key design decisions

- **Money and locking:** all balance changes happen in database transactions.
  Transfers lock accounts in ID order to avoid deadlocks; a CHECK constraint
  rejects negative balances. Payouts debit the tenant by the full amount,
  credit `amount - fee` to the recipient, and credit the fee to
  `platform_fee_escrow`; the 1% fee is integer division (rounded down).
- **Idempotency:** transfers and uploads require `Idempotency-Key` and claim
  it in the same transaction as the work, using `(scope, key)` plus a SHA-256
  payload/file hash. A retry returns the stored result and moves no money or
  creates no batch; same key with a different payload returns `409`. Only
  successful commits store a key. Keys never expire. Replay and mock-mode
  changes take no key.
- **Ingestion:** uploads are streamed to a shared volume, capped at 100 MB
  (105 MB multipart headroom, matched by nginx). The CSV is read in
  5,000-row chunks; header matching tolerates a UTF-8 BOM and whitespace. Each
  chunk commits its payouts/error rows and `rows_processed` progress together.
- **Stale data:** `(tenant_id, external_ref)` is unique. A row only updates an
  existing payout while it is `CREATED` and its `updated_at` is newer; stale
  or duplicate rows are ignored. Invalid CSV rows are recorded per row and do
  not fail the batch.
- **Settlement:** the worker settles `CREATED` payouts only from `COMPLETED`
  batches, one transaction per payout using `FOR UPDATE ... SKIP LOCKED` and
  accounts locked in ID order. Unknown, self or escrow recipients fail as
  `invalid_recipient`; underfunded tenants fail as `insufficient_balance`;
  failures move no money. Status, `settled_at`, reason and the webhook event
  commit atomically.
- **Webhooks:** events are saved with each state change and sent signed with
  HMAC-SHA256 (`X-PulsePay-Signature` = hex HMAC of
  `<timestamp>.<payload>`, plus `X-PulsePay-Event-ID` and
  `X-PulsePay-Timestamp`). Each tenant gets at most 25 in-flight attempts and
  drains continuously, so slow tenants do not block others. Attempts time out
  at 5s and retry up to 5 times with 2s/4s/8s/16s backoff, then stay `FAILED`
  until replayed. Only the oldest pending event per payout is eligible, so
  status updates arrive in order; replaying a superseded event is rejected.
- **Reads:** payouts and webhook events use keyset pagination. Analytics use
  the last 24h of `settled_at`, are cached in Redis (default 10s TTL) with
  singleflight on misses, and `?refresh=1` reloads from Postgres. Unknown
  tenant/account IDs return `404 TENANT_NOT_FOUND` on tenant-scoped endpoints
  and mock-mode management.
- **Operations:** structured zap logs (`LOG_LEVEL`/`LOG_FORMAT`), Prometheus
  metrics on both processes, configurable CORS, and raw Postgres/Redis
  readiness on `/health`.

## If the worker is force-killed mid-job

- **Ingestion** resumes from the last committed chunk: rows and
  `rows_processed` commit together, and `INGESTING` batches are picked up
  again.
- **Settlement** rolls back the unfinished transaction and retries the payout;
  it remains `CREATED`, so each payout is debited at most once.
- **Webhooks** are at-least-once: a crash after the POST succeeds but before
  the result is saved can resend the event. In-flight attempts interrupted by
  shutdown stay `PENDING`. Receivers should de-duplicate on
  `X-PulsePay-Event-ID`.

Tested by killing the worker during ingestion and settlement of 50,000 rows:
all payouts settled once, fees were collected once, and the total balance was
unchanged.

## What breaks first at 100× scale

1. **Webhook throughput:** 25 in-flight attempts per tenant and per-payout
   ordering build a backlog for very large uploads; per-tenant rate limits,
   tunable concurrency and larger batches are needed.
2. **Fee escrow row:** every settlement updates `platform_fee_escrow`; shard
   it or post fees in bulk.
3. **Single worker:** ingestion and settlement need multi-instance job
   claiming and sharding before scaling out.
4. **Table growth:** idempotency keys never expire and analytics scan 24h of
   payouts on each cache miss; pre-aggregate totals, partition, and expire old
   events and keys.
