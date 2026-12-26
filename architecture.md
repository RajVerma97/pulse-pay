# PulsePay Architecture

A Go API and a single Go worker, with PostgreSQL as the source of truth and
the work queue. Redis caches analytics.

## Key decisions
- **Money:** balances change inside database transactions. Transfers lock
  accounts in ID order to avoid deadlocks; a CHECK constraint blocks overdrafts.
- **Fee:** the 1% platform fee is taken out of the payout amount.
- **Idempotency:** transfers and uploads commit the key with the work. Only
  successes are stored. Keys do not expire. Replay and mock mode take no key.
- **Ingestion:** uploads are streamed to a shared volume with a 100 MB file
  cap (and 105 MB multipart request headroom for headers/boundaries); the CSV
  is read in 5,000-row chunks and header comparison tolerates a UTF-8 BOM and
  surrounding whitespace. Rows and progress commit together.
- **Stale data:** `(tenant_id, external_ref)` is unique. Only a newer row can
  change a payout, and only while it is unpaid.
- **Webhooks:** events are saved with the state change and sent signed with
  HMAC-SHA256 (`X-PulsePay-Signature` is the hex HMAC-SHA256 of
  `<timestamp>.<payload>` using the tenant secret; requests also carry
  `X-PulsePay-Event-ID` and `X-PulsePay-Timestamp`). A healthy tenant drains
  due batches continuously, with at most 25 delivery attempts in flight.
  Each attempt times out after 5s, is retried up to 5 attempts with
  exponential backoff (2s, 4s, 8s, 16s), then the event is FAILED until
  replayed. Only the oldest pending event per payout is eligible at a time,
  so status changes arrive in order; replaying a superseded event is
  rejected. The mock `delay` mode waits 10s, intentionally exceeding the
  5s timeout to exercise timeout/retry/failure behaviour.
- **Reads:** keyset pagination for payouts and webhook events; payout rows
  expose `settled_at` and the settlement failure `reason`. Analytics use
  settlement time (`payouts.settled_at`) and are cached in Redis, with
  concurrent misses sharing one load. `?refresh=1` bypasses the cache, reloads
  from Postgres and refreshes the cached entry. Unknown tenant/account IDs
  return `404 TENANT_NOT_FOUND` on all tenant-scoped endpoints and mock-mode
  management.
- **Operations:** structured zap logs honour `LOG_LEVEL`/`LOG_FORMAT`; CORS
  origins are configurable via `CORS_ALLOWED_ORIGINS`; `/health` reports raw
  Postgres/Redis readiness for probes.

## Frontend
The console is a React 19 + Vite + TypeScript SPA in `frontend/`. nginx serves
the static build and reverse-proxies `/api/*` to `api:8080`, keeping requests
same-origin.

- `src/api.ts` parses the standard response envelope into typed responses and
  throws `ApiError` with HTTP status/code; raw endpoints (`/health`, error CSV,
  `/metrics`, the `POST /mock-webhook/:tenantId` receiver) are handled outside
  that parser. Mock-mode `GET`/`PUT` endpoints use the standard envelope.
- Live views poll stateless APIs: the total system balance every 2s; readiness
  (`GET /health`, shown in the sidebar status card) every 5s; analytics every
  10s; webhook events every 2s; payouts every 3s. The analytics, webhook
  events, payouts and mock-mode polls only run while the tab is visible.
  The sidebar status card shows the raw `/health` response plus Postgres and
  Redis service states. Overview **Refresh** calls
  `/analytics?refresh=1` to bypass the Redis cache.
- Payout and webhook tables use keyset cursor pagination (`after`, `limit`).
  Each page request fetches `limit + 1` rows to detect whether a next page
  exists without opening an empty page on exact page-size counts. Webhook
  status filtering is server-side, and all tab counts cover the same latest
  100 events. Superseded failed events are labelled from the API's
  `superseded` flag and cannot be replayed from the console; the API enforces
  the same rule.
- Mock receiver modes are fetched on load and resynced every 10s (while the
  tab is visible), so API restarts do not leave stale mode selections in the
  UI.
- Upload validation mirrors backend constraints before submission: `.csv`
  extension, non-empty file, 100 MB file limit, required header (BOM/whitespace
  tolerant) and row count (quote-aware, non-blank CSV records). The API caps
  the file part at 100 MB while allowing a 105 MB multipart request for
  headers/boundaries and streams it to disk; nginx sets
  `client_max_body_size 105m` to match that headroom so an oversized file
  still reaches the API's JSON `413 FILE_TOO_LARGE` response. `npm run lint`
  and `npm test` cover frontend lint and unit tests (CSV row counting).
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
- One worker only. Keyset pagination uses the exclusive `id < after` cursor,
  so it does not depend on a single ingester inserting IDs in order.
- A crash during upload or after a batch finishes (before file cleanup) can
  leave an unused file behind; the mock receiver rejects stale event IDs but
  production receivers should still de-duplicate on `X-PulsePay-Event-ID` and
  ignore older `occurred_at` values.

## What breaks first at 100x
1. **Webhook throughput:** per-tenant delivery is bounded to `perTenant` (25)
   concurrent attempts and drained continuously, but very large uploads still
   build a backlog; add configurable concurrency/rate limits and larger batch
   sizes.
2. **Fee escrow row:** every settlement updates it. Shard it or post fees in bulk.
3. **Single worker:** needs job claiming with `SKIP LOCKED` before scaling out.
4. **Analytics and table growth:** pre-aggregate totals, partition and expire
   old events and keys.