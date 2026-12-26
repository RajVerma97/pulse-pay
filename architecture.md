# PulsePay Architecture

PulsePay is a small payout ledger and batch payout pipeline. One Go codebase
builds two binaries — an HTTP `api` and a background `worker` — and a React
console is served by nginx. PostgreSQL is the source of truth and the work
queue. Redis is used only to cache analytics reads.

## System overview

```
Browser (React SPA, Compose port 3000)
   │  same-origin requests to /api/*
   ▼
nginx (frontend container)
   ├── /        → static SPA build
   └── /api/*   → proxy to api:8080 (strips /api prefix)
                    │
                    ▼
                 api:8080 (Gin)
                   ├── PostgreSQL  (all state, migrations, work queue)
                   ├── Redis       (analytics cache, /health ping)
                   └── uploads volume (/data/uploads)
                          ▲
                          │ shared Docker volume
worker                    │
   ├── ingestion loop   ──┘  reads + deletes CSVs
   ├── settlement loop  ──► PostgreSQL
   ├── webhook sender   ──► HTTP POST to tenant endpoints
   └── metrics :9090 (host port 9091)
```

Both `api` and `worker` build from the same Go module and run the same
`internal/bootstrap` startup: load config, initialise zap logging, connect to
Postgres (pool max 10 connections by default), run embedded goose migrations
serialised by a Postgres session lock, connect to Redis and ping it. A process
exits if Postgres or Redis is unreachable at startup.

### Components

| Component | Responsibility |
| --- | --- |
| `cmd/api` | Gin HTTP server: wallet transfers, batch upload/progress/errors, payout listing, analytics, webhook events/replay, mock receiver + mode control, `/health`, `/metrics`. Runs migrations at startup. Graceful shutdown with `SERVER_SHUTDOWN_TIMEOUT` (default 8s). |
| `cmd/worker` | Runs three loops in one process: ingestion, settlement, webhook delivery. Signals cancel the shared context; metrics server on `WORKER_METRICS_PORT` (default 9090). |
| `cmd/generate-payouts` | Prints a 500,000-row CSV to stdout with deliberate malformed, duplicate and stale rows for load testing. |
| PostgreSQL 15 | Ledger accounts, transfers, idempotency keys, batches, payouts, row errors, webhook events/endpoints. Also acts as the job queue via status columns and `SKIP LOCKED`. |
| Redis 7 | Analytics response cache and singleflight key only; not a source of truth. |
| `frontend/` | React 19 + Vite + TypeScript SPA compiled to static assets, served by nginx which also reverse-proxies `/api/`. |

## Design decisions at a glance

- **Money:** balances change inside database transactions. Transfers lock
  accounts in ID order to avoid deadlocks; a CHECK constraint blocks overdrafts.
- **Fee:** the 1% platform fee is taken out of the payout amount, rounded down
  in integer cents.
- **Idempotency:** transfers and batch uploads claim their key inside the same
  transaction as the work, so the key and the result commit or roll back
  together. Only successes are stored. Keys do not expire. Replay and mock-mode
  changes take no key.
- **Ingestion:** uploads are streamed to a shared volume with a 100 MB file cap
  (and 105 MB multipart request headroom for headers/boundaries); the CSV is
  read in 5,000-row chunks and header comparison tolerates a UTF-8 BOM and
  surrounding whitespace. Rows and progress commit together.
- **Stale data:** `(tenant_id, external_ref)` is unique. Only a newer row can
  change a payout, and only while it is still `CREATED`.
- **Webhooks:** events are saved with the state change and sent signed with
  HMAC-SHA256 (`X-PulsePay-Signature` is the hex HMAC-SHA256 of
  `<timestamp>.<payload>` using the tenant secret; requests also carry
  `X-PulsePay-Event-ID` and `X-PulsePay-Timestamp`). A healthy tenant drains
  due batches continuously, with at most 25 delivery attempts in flight.
  Each attempt times out after 5s, is retried up to 5 attempts with
  exponential backoff (2s, 4s, 8s, 16s), then the event is `FAILED` until
  replayed. Only the oldest pending event per payout is eligible at a time,
  so status changes arrive in order; replaying a superseded event is rejected.
  The mock `delay` mode waits 10s, intentionally exceeding the 5s timeout to
  exercise timeout/retry/failure behaviour.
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

## Data model

Accounts double as **tenants** (who upload batches) and **recipients** (who
receive payouts). All money is stored as integer cents.

| Table | Columns / purpose | Constraints and indexes |
| --- | --- | --- |
| `accounts` | `id TEXT`, `balance_cents BIGINT`, `created_at`. Seeded with `foodfast`, `shopkart`, `platform_fee_escrow`, `alice`, `bob`. | PK `id`; `CHECK (balance_cents >= 0)` prevents overdrafts at the database level. |
| `transfers` | `id BIGSERIAL`, `from_account`, `to_account`, `amount_cents`, `created_at`. Audit log of wallet moves. | FKs to `accounts`; `amount_cents > 0`; `from_account <> to_account`. |
| `idempotency_keys` | `scope`, `key`, `request_hash` (hex SHA-256), `response_body JSONB`, `created_at`. | PK `(scope, key)`. Rows never expire. |
| `payout_batches` | `id`, `tenant_id`, `file_path`, `status`, `rows_processed`, `error_count`, `created_at`. | FK tenant to `accounts`; status in `PENDING`, `INGESTING`, `COMPLETED`, `FAILED`. |
| `payouts` | `id`, `tenant_id`, `batch_id`, `external_ref`, `recipient_account_id`, `amount_cents`, `source_updated_at`, `status`, `created_at`, `settled_at`, `reason`. | Unique `(tenant_id, external_ref)`. `recipient_account_id` intentionally has **no FK** so an unknown recipient fails only that payout, not the whole ingestion chunk. Status in `CREATED`, `SETTLED`, `FAILED`. Partial pending index `(id) WHERE status = 'CREATED'`; page index `(tenant_id, id)`. |
| `payout_errors` | `batch_id`, `row_number`, `raw_row`, `reason`. Per-row parse failures for the error CSV. | PK `(batch_id, row_number)`; FK to batches. |
| `webhook_events` | `id`, `tenant_id`, `payout_id`, `payload JSONB`, `created_at`, `status`, `attempts`, `next_attempt_at`, `last_error`, `latency_ms`. | FKs to `accounts`/`payouts`; status in `PENDING`, `DELIVERED`, `FAILED`; partial due index `(tenant_id, next_attempt_at) WHERE status = 'PENDING'`; list indexes `(tenant_id, id DESC)` and `(tenant_id, status, id DESC)`; ordering index `(payout_id, id)`. |
| `webhook_endpoints` | `tenant_id`, `url`, `secret`. Seeded for `foodfast` and `shopkart` pointing at the built-in mock receiver. | PK `tenant_id`; FK to `accounts`. Secrets are plaintext (dev-only setup). |

Analytics queries are supported by `(tenant_id, settled_at) WHERE settled_at
IS NOT NULL` and a covering index
`(tenant_id, settled_at) INCLUDE (recipient_account_id, amount_cents) WHERE
status = 'SETTLED'`.

Migrations are embedded in the binary (`backend/migrations/embed.go`) and run
automatically on startup by both processes; goose uses a Postgres session lock
so only one process applies them at a time.

## Core flows

### 1. Wallet transfer (`POST /transfers`)

1. The handler requires an `Idempotency-Key` header and binds JSON
   `{from_account, to_account, amount_cents}` (all required, amount > 0,
   sender ≠ receiver; failures return `400 BAD_REQUEST`).
2. `wallets.Service.Transfer` opens a transaction and claims the idempotency
   key under scope `transfer:<from_account>` with a SHA-256 hash of the
   request payload.
   - If the key is new, it proceeds.
   - If the key exists with the same hash, it returns the stored transfer ID
     immediately — no money moves.
   - If the key exists with a different hash, it returns `409
     IDEMPOTENCY_CONFLICT`.
3. `LockBalances` selects both accounts with `ORDER BY id FOR UPDATE` in ID
   order (stable lock order avoids A→B / B→A deadlocks) and verifies both
   exist (`404 ACCOUNT_NOT_FOUND`) and the sender has enough money
   (`422 INSUFFICIENT_BALANCE`).
4. It debits the sender, credits the receiver, inserts the `transfers` row,
   stores `{id}` as the saved idempotency response, and commits. Any error
   rolls the transaction back, which also removes the uncommitted key claim —
   only successful transfers are recorded as idempotent requests.

### 2. Batch upload (`POST /tenants/:id/payout-batches`)

1. Requires `Idempotency-Key`; checks the tenant exists (`404
   TENANT_NOT_FOUND`).
2. Streams the multipart `file` part to a temp file in `UPLOAD_DIR` while
   computing its SHA-256. The request body is capped at 105 MB and the file
   part at 100 MB; exceeding either returns `413 FILE_TOO_LARGE`, malformed
   multipart returns `400 INVALID_UPLOAD`. Memory use stays flat because the
   upload is copied, not buffered.
3. `payouts.Service.CreateBatch` opens a transaction, re-checks tenancy,
   claims the idempotency key under scope `payout_batch:<tenant>` with the file
   hash, inserts a `PENDING` batch, saves `{id}` as the response and commits.
4. A retry with the same key and identical file returns `202 {id}` for the
   original batch and deletes the freshly uploaded temp copy. The same key
   with different content returns `409 IDEMPOTENCY_CONFLICT`. A newly created
   batch keeps its file for the worker and returns `202 {id}` under the
   standard response envelope.

### 3. Ingestion (worker)

`ingest.Processor` polls every 2s for the oldest batch with status `PENDING`
or `INGESTING` (including `INGESTING` is what lets a killed worker resume).

1. It opens the CSV and validates the header against
   `external_ref,recipient_account_id,amount_cents,updated_at`, stripping an
   optional UTF-8 BOM from the first field and trimming surrounding
   whitespace. If the file cannot be opened or the header is invalid, the
   batch is marked `FAILED` and the file is removed.
2. Otherwise the batch becomes `INGESTING` and rows are read with
   `encoding/csv` (`FieldsPerRecord = -1`, so per-row column errors are
   recorded as row errors rather than aborting the file).
3. Rows already covered by `rows_processed` are skipped, making restarts
   resume from the last committed chunk. Each row is validated:
   malformed CSV, wrong column count, missing ref/recipient, invalid UTF-8/NUL
   text, non-positive or non-integer amount, and non-RFC3339 `updated_at`
   become `payout_errors` rows carrying the raw line and reason.
4. Valid rows are upserted with one SQL statement per row in a pgx batch:
   ```sql
   INSERT INTO payouts (...)
   ON CONFLICT (tenant_id, external_ref) DO UPDATE SET
       batch_id = EXCLUDED.batch_id,
       recipient_account_id = EXCLUDED.recipient_account_id,
       amount_cents = EXCLUDED.amount_cents,
       source_updated_at = EXCLUDED.source_updated_at
   WHERE payouts.status = 'CREATED'
     AND EXCLUDED.source_updated_at > payouts.source_updated_at
   ```
   Only a newly inserted payout emits a `CREATED` webhook event; a stale or
   duplicate row is ignored, and an update to a still-`CREATED` payout emits
   no extra event (settlement later records the final values).
5. Every 5,000 rows (and the final partial chunk) a transaction submits the
   batch of inserts/error rows **and** updates the batch progress with an
   optimistic guard (`WHERE rows_processed = <previous>`); if progress changed
   underneath it, `ErrProgressChanged` rolls the whole chunk back. On commit,
   the row/error metrics increment.
6. At EOF the batch becomes `COMPLETED`, the CSV file is deleted, and metrics
   update. A database error leaves the batch `INGESTING` with its file intact;
   the loop logs and retries from committed progress.

Batch lifecycle: `PENDING → INGESTING → COMPLETED` (or `FAILED` when the file
cannot be opened/parsed at the header level). Per-row failures never fail the
batch; they are counted in `error_count` and downloadable via the raw error CSV
endpoint.

### 4. Settlement (worker)

`settle.Settler` polls every 2s for the oldest `CREATED` payout whose batch is
`COMPLETED` (so partial uploads never settle early):

1. Within a transaction it selects the payout with `FOR UPDATE OF p SKIP
   LOCKED`, then locks the tenant, recipient and `platform_fee_escrow`
   accounts in ID order with `FOR NO KEY UPDATE` (compatible with foreign-key
   checks done during ingestion).
2. It decides the outcome:
   - recipient account does not exist, equals the tenant (self-payout), or is
     `platform_fee_escrow` → `FAILED`, reason `invalid_recipient`;
   - tenant balance below `amount_cents` → `FAILED`, reason
     `insufficient_balance`;
   - otherwise `SETTLED`.
3. On settlement the fee is `amount_cents / 100` (integer floor, so amounts
   under 100¢ pay 0 fee): debit tenant by the full amount, credit recipient by
   `amount - fee`, credit `platform_fee_escrow` by `fee`. Failed payouts move
   no money.
4. The same transaction sets `payouts.status`, `settled_at = now()` and
   `reason`, inserts a `SETTLED`/`FAILED` webhook event with `payout_id`,
   `external_ref`, `status`, `reason` and UTC `occurred_at`, and commits.
5. Metrics count settled payouts and failed payouts by reason. A crash rolls
   back the whole transaction, so the payout remains `CREATED` and is retried
   after restart. Because the ledger invariant is enforced by transactions and
   the non-negative balance CHECK, fees internally move money between accounts
   and the sum of all balances is unchanged.

### 5. Webhook delivery and replay (worker + API)

**Event creation.** Events are written in the same transaction as the state
change: `CREATED` during ingestion insert, `SETTLED`/`FAILED` during
settlement. At-least-once delivery is assumed: a crash after the HTTP request
succeeds but before the result is saved can resend the same event.

**Scheduling.** `webhooks.Sender` polls every 1s:

- `DueEndpoints` finds tenants whose endpoint has at least one pending event
  with `next_attempt_at <= now()` and no older pending event for the same
  payout.
- A per-tenant `busy` map guarantees at most one sender goroutine per tenant
  per worker process; slow tenants do not block others.
- `sendBatch` repeatedly calls `DueEvents` (up to 25 events, ordered by
  `next_attempt_at, id`) and sends each in its own goroutine, waiting for the
  batch before requesting more. It stops when fewer than 25 events were due,
  so a healthy tenant drains its backlog continuously rather than one batch
  per tick.
- The pending-events gauge is refreshed from Postgres every 5s.

**Per-attempt delivery.** Each POST has a 5s client timeout (HTTP transport
with 200 idle connections / 100 per host). It sets `Content-Type:
application/json`, `X-PulsePay-Event-ID`, `X-PulsePay-Timestamp` (Unix
seconds) and `X-PulsePay-Signature` = hex HMAC-SHA256 of
`<timestamp>.<payload bytes>` keyed by the tenant's secret. Any 2xx is success
(`DELIVERED`); a transport error, timeout or non-2xx records `PENDING` with a
backoff of `1s << attempts` (2s, 4s, 8s, 16s after attempts 1–4) and the error
text; reaching 5 attempts marks the event `FAILED`. `latency_ms` is recorded.
If the worker context is cancelled, in-flight deliveries return without saving
a result, leaving those events pending for the next worker. The delivered,
retry and failed outcomes increment metrics and the attempt duration histogram.

**Ordering and replay.** Only the oldest still-`PENDING` event for a payout is
eligible, so `CREATED` is delivered before `SETTLED`/`FAILED`; an older event
waiting on backoff also blocks newer events for that same payout. Payments for
different payouts/tenants are independent.

- `GET /tenants/:id/webhook-events?status=&after=&limit=` lists newest first
  (`id < after` keyset), optionally filtered by status; each row carries a
  computed `superseded` flag (a newer event exists for that payout).
- `POST /tenants/:id/webhook-events/:eventId/replay` only resets `FAILED`
  events to `PENDING` (`attempts = 0`, `next_attempt_at = now()`, clearing
  `last_error`/`latency_ms`). It rejects any event with a newer event for the
  same payout (`409 EVENT_SUPERSEDED`), non-failed events (`409
  EVENT_NOT_FAILED`), and unknown/cross-tenant events (`404 EVENT_NOT_FOUND`).

**Built-in mock receiver.** `POST /mock-webhook/:tenantId` is the dev target
for seeded endpoints. Its mode is stored in an in-memory per-tenant map
(default `ok`): `error` returns 500, `delay` sleeps 10s (past the 5s timeout)
or until the request is cancelled, and `ok` returns 200. It does not verify
signatures. For successful-mode requests it parses `payout_id` and
`X-PulsePay-Event-ID`; if the event ID is older than the highest accepted for
that payout it returns `409`, otherwise 200. Modes and the accepted-ID map
live in memory, so restarts reset them (the console resyncs modes every 10s).
Mode `GET`/`PUT /mock-webhook/:tenantId/mode` use the standard envelope and
validate the tenant exists; mode must be `ok`, `error` or `delay`.

### 6. Analytics read path

`GET /tenants/:id/analytics` first verifies the tenant exists (unknown =>
`404 TENANT_NOT_FOUND`). Over the last 24 hours, using `settled_at`:

- `total_volume_cents` = sum of `amount_cents` for `SETTLED` payouts;
- `failure_rate` = failed payouts ÷ (`SETTLED` + `FAILED`) payouts;
- `top_recipients` = top 10 settled recipients by total amount, tie-broken by
  `recipient_account_id`.

Without `refresh`, results are served through Redis key `analytics:<tenant>`
with TTL `CACHE_TTL` (default 10s). `redis.Remember` reads the key, and on a
miss uses `golang.org/x/sync/singleflight` so concurrent misses in one process
share a single load (5s timeout detached from the first caller's cancellation)
before caching the result. Cache read/write errors are treated as best-effort
(a cache outage falls through to Postgres; the API only refuses to start if
Redis is unreachable at boot). With `?refresh=1` the handler loads directly
from Postgres and overwrites the cache, ignoring cache write errors.

## Concurrency, consistency and recovery

- **Atomic work:** transfer = idempotency claim + both balance updates +
  transfer row + saved response. Settlement = payout status + balance
  movements + webhook event. Ingestion = up to 5,000 payout/error rows +
  progress counters. All are single Postgres transactions.
- **Deadlock avoidance:** both transfer and settlement lock accounts in
  account-ID order. Settlement claims payouts with `SKIP LOCKED`; ingestion
  uses a guarded progress update.
- **Idempotency:** see above; the primary key `(scope, key)` makes concurrent
  duplicate transfers/upload requests wait on the first transaction instead
  of executing twice.
- **At-least-once webhooks:** receivers should verify
  `X-PulsePay-Signature`/`X-PulsePay-Timestamp` and de-duplicate on
  `X-PulsePay-Event-ID`; the mock rejects strictly older event IDs per payout
  but production receivers should also ignore stale `occurred_at` values.

## If the worker is force-killed

- **Ingestion** resumes from the last committed chunk (`rows_processed` is
  committed with the rows); a batch left `INGESTING` is picked up again.
- **Settlement** rolls back any unfinished transaction and retries it; the
  payout stays `CREATED`.
- **Webhooks** may be sent twice (at-least-once). Events stay `PENDING` until
  a result is saved; an in-flight attempt interrupted by shutdown is left
  pending (and may have reached the receiver).

Tested by killing the worker during ingestion and settlement of 50,000 rows:
every payout settled, with one debit each, two events per payout, and the
total balance unchanged.

## Idempotency semantics

| Aspect | Behavior |
| --- | --- |
| Scopes | `transfer:<from_account>` and `payout_batch:<tenant_id>`; the same key string in different scopes or from different senders is independent. |
| Fingerprint | SHA-256 of the canonical JSON payload (`[from, to, amount]` for transfers; the uploaded file's SHA-256 string for batches). |
| Stored response | `{id}` JSONB, written before commit; replayed with the original `201`/`202` status. |
| Failure behavior | Transfers roll back the claim on any error, so only successful requests consume a key. Batch upload claims when the `PENDING` batch is created; later ingestion failure does not change the stored `{id}` — retrying the upload returns the same batch. |
| Expiry | None; `idempotency_keys` grows without bound. |
| Conflicts | Reusing a key with a different hash returns `409 IDEMPOTENCY_CONFLICT`. |
| Exempt endpoints | Webhook replay and mock-mode changes require no key. |

## API conventions, tenancy and security

- **Envelope:** standard responses are
  `{"success": true, "data": ...}`; errors are
  `{"success": false, "error": {"code", "message"}}`. Raw exceptions are
  `GET /health`, the error CSV download (`text/csv`), `GET /metrics`, and the
  mock receiver's bare status response.
- **Error handling:** handlers return package-level `httpx.NewError(status,
  code, message)` values through `httpx.FailureResponse`. Expected errors are
  returned to the client; unexpected errors (and panics, via middleware) are
  logged with request context and replaced with `500 INTERNAL "internal
  error"`. `Error` fields are private to prevent ad-hoc construction.
- **Error codes in use:** `BAD_REQUEST`, `IDEMPOTENCY_CONFLICT`,
  `ACCOUNT_NOT_FOUND`, `INSUFFICIENT_BALANCE`, `TENANT_NOT_FOUND`,
  `INVALID_UPLOAD`, `FILE_TOO_LARGE`, `NOT_FOUND`, `EVENT_NOT_FOUND`,
  `EVENT_NOT_FAILED`, `EVENT_SUPERSEDED`, `INVALID_MODE`, `INVALID_STATUS`,
  `INTERNAL`.
- **Tenancy:** there is no authentication or authorisation (assessment/demo
  scope). A "tenant" is simply an account ID present in the URL path; every
  tenant-scoped endpoint and mock-mode endpoint validates it against
  `accounts` and returns `404 TENANT_NOT_FOUND` otherwise. Batch progress and
  error reports also enforce batch ownership by `tenant_id`; payout and
  webhook queries filter by tenant; replay filters by both tenant and event
  ID. Transfers and unknown-recipient validation operate on account IDs
  directly.
- **Input/transport safety:** SQL is parameterised; uploads are capped and
  streamed; nginx sets `client_max_body_size 105m`, `X-Content-Type-Options:
  nosniff` and `X-Frame-Options: DENY`; CORS allows only configured origins
  (default localhost ports 3000/5173) and answers preflight for
  `Content-Type`, `Idempotency-Key`, `X-Request-ID`, `Authorization`.
- **Webhook authenticity:** HMAC-SHA256 signature as described above; secrets
  are stored in plaintext in `webhook_endpoints`, are dev values for seeded
  tenants, and there is no rotation or encryption. The mock receiver does not
  verify signatures.
- **Operational limits:** Compose sets memory/CPU limits (api and worker
  256 MB / 0.5 CPU; Postgres 512 MB with `max_connections=25`; Redis 128 MB)
  and `restart: unless-stopped`; the API HTTP server sets
  `ReadHeaderTimeout=5s`; the worker metrics server also uses 5s.

## Observability

- **Logging:** zap structured logs (`LOG_LEVEL` default `info`, `LOG_FORMAT`
  default `json`); request middleware logs method, path, route, status and
  duration; failures log error and request context; panics log stack traces.
  Worker logs ingestion/settlement/webhook errors and lifecycle events.
- **Metrics:** both processes register the same collectors in
  `internal/metrics` but each serves only its own process-local registry.
  `api` exposes `GET /metrics` on `PORT`; worker serves its own on
  `WORKER_METRICS_PORT` (default 9090; Compose maps host 9091). HTTP metrics
  skip `/metrics` itself.
  - API: `pulsepay_http_requests_total{method,route,status}`,
    `pulsepay_http_request_duration_seconds{method,route}` (unmatched routes
    use `route="unmatched"`), `pulsepay_transfers_total{outcome}` where
    outcome is `success`, `bad_request`, `conflict`, `insufficient`,
    `not_found` or `error`.
  - Pipeline collectors (incremented by whichever process handles the
    operation): `pulsepay_payout_batches_created_total`,
    `pulsepay_payout_batches_completed_total`,
    `pulsepay_payout_batches_failed_total`,
    `pulsepay_payout_rows_processed_total`,
    `pulsepay_payout_row_errors_total`, `pulsepay_payouts_settled_total`,
    `pulsepay_payouts_failed_total{reason}`,
    `pulsepay_webhook_delivery_attempts_total{outcome}` (delivered/retry/
    failed), `pulsepay_webhook_delivery_duration_seconds`,
    `pulsepay_webhook_events_pending`.
- **Health:** `GET /health` pings Postgres and Redis with a 2s timeout and
  returns raw JSON `{status, postgres, redis}`; status is `503` and
  `unavailable` if either ping fails. The console polls it every 5s and shows
  the raw state in its sidebar card.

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

## Fixed behavior constants

| Setting | Value |
| --- | --- |
| Upload file cap / multipart request cap / nginx body cap | 100 MB / 105 MB / 105 MB |
| Ingestion chunk size / poll interval | 5,000 rows / 2s |
| Settlement poll interval | 2s |
| Fee | `amount_cents / 100` (1%, floored) |
| Analytics window / cache key / default TTL | last 24h by `settled_at` / `analytics:<tenant>` / 10s (`CACHE_TTL`) |
| Webhook poll / in-flight per tenant / max attempts / timeout | 1s / 25 / 5 / 5s |
| Webhook backoff after failed attempts | 2s, 4s, 8s, 16s |
| Webhook pending gauge refresh | 5s |
| Mock receiver `delay` | 10s (exceeds 5s timeout) |
| Payout list pagination | ascending `id > after`, default limit 50, max 200 |
| Webhook list pagination | descending `id < after`, default limit 100, max 200 |
| API shutdown timeout / DB pool / Redis pool | 8s (`SERVER_SHUTDOWN_TIMEOUT`) / 10 conns / 10 conns |
| Webhook HTTP transport | 200 max idle, 100 per host |

Environment variables and local usage are documented in
[`README.md`](./README.md) and [`.env.example`](./.env.example).

## Testing and verification

- **Go unit tests:** `cd backend && go test ./...` covers config parsing,
  helpers, idempotency payload hashing, transfer outcome classification,
  webhook HMAC signing and non-2xx handling, mock mode/stale-event logic, CSV
  header normalisation and row parsing. `go vet ./...` and `go build ./...`
  are the companion checks; the tests are unit-level and do not need a
  database.
- **Frontend:** `npm test` (Vitest) covers CSV validation helpers;
  `npm run lint`, `npm run typecheck` and `npm run build` cover static checks
  and the production bundle.
- **End-to-end:** `./scripts/verify.sh` requires the Compose stack running and
  otherwise idle (override the base URL with `API=...`). It checks: 20
  concurrent transfers with one idempotency key produce one response; 50
  opposing transfers all commit (deadlock/locking behaviour); changed payload
  → 409 and overdraft → 422; a stale CSV row does not overwrite a newer one;
  killing the worker mid-ingestion and mid-settlement of 50,000 rows still
  settles every payout exactly once with the 1% fee in escrow, two events per
  payout, no negative balances and unchanged total balance; then it drains the
  webhook backlog and verifies a `delay` tenant does not block a healthy
  tenant's deliveries within 15s.
- **Dev reset:** `./scripts/reset-dev.sh` clears payouts/batches/transfers/
  events/idempotency keys/uploads, restores seeded balances and restarts
  api/worker so in-memory mock modes reset to `ok`.

## Limitations and open questions

- **One worker only.** Ingestion, settlement and webhook delivery assume a
  single worker process; the `busy` map and resumable ingestion progress are
  process-local. Worker force-kill recovery is exercised end-to-end by
  `scripts/verify.sh`, not by Go unit tests.
- **No authentication/authorisation.** Tenant IDs, account IDs and replay
  endpoints are trusted from the URL/body; the mock receiver and mode
  endpoints are unauthenticated. A production deployment needs authN/Z,
  per-tenant credentials, secret encryption/rotation and TLS.
- **Idempotency keys never expire** and accumulate; no cleanup job exists.
- **Failed payouts cannot be retried by re-uploading.** The upsert only
  updates `CREATED` payouts; a `FAILED` payout with the same `(tenant_id,
  external_ref)` stays failed permanently, and there is no payout-retry
  endpoint.
- **Webhook delivery is at-least-once and capped.** After 5 failed attempts
  an event stays `FAILED` until manually replayed; per-payout ordering means
  an older event in backoff blocks newer events for that same payout (head-of-
  line blocking) until it succeeds or fails. There is no scheduled replay,
  archive/retention policy or rate limit per endpoint.
- **Crash leftovers:** a crash during upload or after an ingestion batch
  completes (before file cleanup) can leave an unused temp/CSV file behind; no
  sweeper removes them.
- **Hot rows and on-demand analytics:** every settlement updates the single
  `platform_fee_escrow` row, and analytics queries scan 24h of payouts per
  tenant (cache TTL 10s, singleflight is per-process only, so multiple API
  replicas would each load on a shared miss).
- **Dev-only mock state:** mock modes and accepted-event-ID de-duplication are
  in memory and reset on restart; the mock receiver does not verify HMAC
  signatures. Production receivers should verify signatures/timestamps and
  de-duplicate on `X-PulsePay-Event-ID`.
- **Process-local metrics:** API and worker each expose their own registry;
  aggregating metrics requires scraping both.
- **Keyset pagination** uses the exclusive `id < after` cursor for webhook
  events and `id > after` for payouts, so pagination does not depend on a
  single ingester inserting IDs in order.

## What breaks first at 100x

1. **Webhook throughput:** per-tenant delivery is bounded to `perTenant` (25)
   concurrent attempts and drained continuously, but very large uploads still
   build a backlog; add configurable concurrency/rate limits and larger batch
   sizes.
2. **Fee escrow row:** every settlement updates it. Shard it or post fees in
   bulk.
3. **Single worker:** needs job claiming with `SKIP LOCKED` before scaling out.
4. **Analytics and table growth:** pre-aggregate totals, partition and expire
   old events and keys.
