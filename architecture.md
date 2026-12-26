# PulsePay Architecture

A Go API and a single Go worker share PostgreSQL as the source of truth and
work queue; Redis caches analytics; nginx serves a React SPA and proxies
`/api/*` to the API.

## Key design decisions

- **Money:** balance changes happen in database transactions. Transfers lock
  accounts in ID order to avoid deadlocks; a CHECK blocks overdrafts. A payout
  debits the tenant by the amount, credits the recipient `amount - fee` (1%,
  floored) and credits `platform_fee_escrow`.
- **Idempotency:** transfers and uploads require `Idempotency-Key`, claimed in
  the same transaction as the work with a SHA-256 payload/file hash. A retry
  returns the stored result without moving money or creating another batch;
  same key/different payload is `409`; only successes are stored; keys never
  expire. Replay and mock-mode changes take no key.
- **Ingestion:** uploads stream to a shared volume, capped at 100 MB (105 MB
  multipart headroom, matched by nginx). CSV is read in 5,000-row chunks with
  BOM/whitespace-tolerant headers; rows, row errors and `rows_processed`
  commit together. `(tenant_id, external_ref)` is unique; only a newer row
  updates a `CREATED` payout, and stale/duplicate rows are ignored.
- **Settlement:** the worker settles `CREATED` payouts only from `COMPLETED`
  batches, one transaction per payout with `SKIP LOCKED` and accounts locked
  in ID order. Unknown, self or escrow recipients fail as `invalid_recipient`;
  low balance fails as `insufficient_balance` (no money moves). Status,
  `settled_at`, reason and the webhook event commit atomically.
- **Webhooks:** events commit with the state change and are sent signed with
  HMAC-SHA256 (`X-PulsePay-Signature` over `<timestamp>.<payload>`, plus
  `X-PulsePay-Event-ID`/`X-PulsePay-Timestamp`). Per tenant at most 25
  attempts in flight drain continuously; each times out at 5s, retries up to
  5 times with 2/4/8/16s backoff, then stays `FAILED` until replayed. Only the
  oldest pending event per payout is eligible; superseded replay is rejected.
- **Reads and ops:** keyset pagination; analytics cover the last 24h of
  `settled_at`, use a Redis cache (10s TTL, singleflight) and `?refresh=1`
  reloads. Unknown tenant/account IDs return `404 TENANT_NOT_FOUND`. Zap
  logs, Prometheus metrics and raw Postgres/Redis readiness on `/health`.

## If the worker is force-killed mid-job

- **Ingestion** resumes from the last committed chunk; `INGESTING` batches
  are picked up again.
- **Settlement** rolls back the unfinished transaction and retries the
  payout, which stays `CREATED` — debited at most once.
- **Webhooks** are at-least-once: a crash after POST but before saving the
  result can resend; interrupted attempts stay `PENDING`. Receivers should
  de-duplicate on `X-PulsePay-Event-ID`.

Tested by killing the worker during ingestion and settlement of 50,000 rows:
all payouts settled once, fees collected once, total balance unchanged.

## What breaks first at 100× scale

1. **Webhook throughput:** 25 in-flight per tenant and per-payout ordering
   build a backlog; add tunable concurrency/rate limits and larger batches.
2. **Fee escrow row:** every settlement updates `platform_fee_escrow`; shard
   it or post fees in bulk.
3. **Single worker:** ingestion and settlement need multi-instance job
   claiming and sharding.
4. **Growth:** keys never expire and analytics scan 24h on each miss;
   pre-aggregate, partition, and expire old events and keys.
