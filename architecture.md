# PulsePay Architecture

A Go API and a single Go worker, with PostgreSQL as the source of truth and
the work queue. Redis caches analytics.

## Key decisions
- **Money:** balances change inside database transactions. Transfers lock
  accounts in ID order to avoid deadlocks; a CHECK constraint blocks overdrafts.
- **Fee:** the 1% platform fee is taken out of the payout amount.
- **Idempotency:** transfers and uploads commit the key with the work. Only
  successes are stored. Keys do not expire. Replay and mock mode take no key.
- **Ingestion:** uploads are streamed to a shared volume with a 100 MB request
  cap; the CSV is read in 5,000-row chunks and header comparison tolerates a
  UTF-8 BOM and surrounding whitespace. Rows and progress commit together.
- **Stale data:** `(tenant_id, external_ref)` is unique. Only a newer row can
  change a payout, and only while it is unpaid.
- **Webhooks:** events are saved with the state change, signed with
  HMAC-SHA256, and sent concurrently per tenant. A healthy tenant drains due
  batches continuously; timeout is 5s, with 5 attempts and exponential backoff,
  then FAILED until replayed. Only the oldest pending event per payout is
  eligible at a time, so status changes arrive in order; replaying a superseded
  event is rejected.
- **Reads:** keyset pagination for payouts and webhook events; analytics use
  settlement time (`payouts.settled_at`) and are cached in Redis, with
  concurrent misses sharing one load. `?refresh=1` bypasses the cache, reloads
  from Postgres and refreshes the cached entry.
- **Operations:** structured zap logs honour `LOG_LEVEL`/`LOG_FORMAT`; CORS
  origins are configurable via `CORS_ALLOWED_ORIGINS`; `/health` reports raw
  Postgres/Redis readiness for probes.

## Frontend
The console is a React 19 + Vite + TypeScript SPA in `frontend/`. nginx serves
the static build and reverse-proxies `/api/*` to `api:8080`, keeping requests
same-origin.

- `src/api.ts` parses the standard response envelope into typed responses and
  throws `ApiError` with HTTP status/code; raw endpoints (`/health`, error CSV,
  `/metrics`, mock receiver) are handled outside that parser.
- Live views poll stateless APIs: balance every 2s, readiness (`GET /health`)
  every 5s, analytics every 10s, webhook events every 2s while visible, and
  payouts every 3s. The sidebar shows the raw `/health` API, Postgres and Redis
  states. Overview **Refresh** calls `/analytics?refresh=1` to bypass Redis.
  Mock receiver modes are fetched on load and resynced every 10s, so API
  restarts do not leave stale mode selections in the UI.
- Payout and webhook tables use keyset cursor pagination (`after`, `limit`).
  Each page request fetches `limit + 1` rows to detect whether a next page
  exists without opening an empty page on exact page-size counts. Webhook
  status filtering is server-side, and its tab counts intentionally cover only
  the latest 100 events. Superseded failed events are labelled and cannot be
  replayed from the console; the API enforces the same rule.
- Upload validation mirrors backend constraints before submission: `.csv`
  extension, non-empty file, 100 MB limit, required header (BOM/whitespace
  tolerant) and row count. The API caps the multipart request at 100 MB and
  streams it to disk; nginx allows 105 MB of headroom so multipart overhead
  still reaches the API's JSON `413 FILE_TOO_LARGE` response.
- The stress lab uses browser `Promise.all`; browser per-origin connection
  limits mean UI stress runs are not true OS-level concurrency tests.
  `scripts/verify.sh` covers full concurrent transfers and worker-kill
  recovery. The webhook burst warns when either tenant has pending events and
  restores the previous mock modes in a `finally` block, even if the run fails
  or is stopped.

## If the worker is force-killed
- **Ingestion** resumes from the last committed chunk.
- **Settlement** rolls back any unfinished transaction and retries it.
- **Webhooks** may be sent twice (at-least-once). Receivers should
  de-duplicate on `X-PulsePay-Event-ID`.

Tested by killing the worker during ingestion and settlement of 50,000 rows:
every payout settled, with one debit each.

## Limitations
- One worker only. Pagination relies on a single ingester inserting IDs in order.
- A crash during upload or after a batch finishes (before file cleanup) can
  leave an unused file behind; the mock receiver rejects stale event IDs but
  production receivers should still de-duplicate on `X-PulsePay-Event-ID` and
  ignore older `occurred_at` values.

## What breaks first at 100x
1. **Webhook throughput:** per-tenant delivery is serialised and batches are
   bounded (`perTenant`), so very large uploads still build a backlog; add
   per-tenant workers/rate limits and larger configurable batches.
2. **Fee escrow row:** every settlement updates it. Shard it or post fees in bulk.
3. **Single worker:** needs job claiming with `SKIP LOCKED` before scaling out.
4. **Analytics and table growth:** pre-aggregate totals, partition and expire
   old events and keys.