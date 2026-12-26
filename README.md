# PulsePay

Multi-tenant bulk payout and webhook platform: a Go API + worker, PostgreSQL,
Redis, and a React operations console — all started with a single
`docker compose up --build`.

For backend design decisions, failure behaviour and scaling notes, see
[`architecture.md`](./architecture.md).

`.env` is optional: `docker-compose.yml` provides defaults for every
environment variable. Copy `.env.example` to `.env` only if you want to
override them (for example to change `PORT` or `FRONTEND_PORT`).

## Prerequisites

- Docker Desktop (with Compose v2) for the full stack.
- Node.js (18+) if you want to run the frontend dev server locally.

## Quick start

```bash
docker compose up --build
```

| Service | URL / port | Purpose |
| --- | --- | --- |
| `frontend` | http://localhost:3000 (`FRONTEND_PORT`) | Operations console (nginx + React build) |
| `api` | http://localhost:8080 (`PORT`) | Go HTTP API (also reachable through the frontend at `/api/*`); Prometheus metrics at `/metrics` |
| `worker` | http://localhost:9091/metrics (`WORKER_METRICS_HOST_PORT`) | CSV ingestion, payout settlement, webhook delivery, and its own Prometheus metrics endpoint |
| `postgres` | internal `postgres:5432` (host `54322`) | Source of truth |
| `redis` | internal `redis:6379` (host `63799`) | Analytics cache |

## Seeded data

Accounts double as tenants (who upload batches) and recipients (who receive
payouts). All balances are stored in cents.

| Account | Role | Seeded balance |
| --- | --- | --- |
| `foodfast` | Tenant **FoodFast** / payout sender | $500,000.00 |
| `shopkart` | Tenant **ShopKart** / payout sender | $800,000.00 |
| `alice` | Demo recipient | $100,000.00 |
| `bob` | Demo recipient | $100,000.00 |
| `platform_fee_escrow` | 1% fee escrow | $0.00 |

- Both tenants have a seeded webhook endpoint pointing at the built-in mock
  receiver (`http://api:8080/mock-webhook/<tenantId>`).
- `alice` and `bob` are the recipients used by the sample CSV files; the
  samples also include `ghost` (unknown recipient) and `foodfast` /
  `platform_fee_escrow` (self / escrow recipients) to demonstrate failure
  cases.
- Settlement debits the tenant by the payout amount, credits the recipient
  with `amount - fee` (1% of the amount, rounded down) and credits the fee to
  `platform_fee_escrow`. A payout fails at settlement with `invalid_recipient`
  (unknown, self, or escrow recipient) or `insufficient_balance` (underfunded
  tenant).
- The seeded total is **$1,500,000.00** — the **Total System Balance** shown
  in the console. `POST /transfers` moves funds between any two accounts, and
  `./scripts/reset-dev.sh` restores these balances.

## Screenshots

Top bar and live overview (demo data loaded via
[`samples/demo-payouts.csv`](./samples/demo-payouts.csv)):

![Dashboard top](docs/screenshots/dashboard-top.png)

Full operations console (overview, batch upload, payouts explorer, webhooks,
stress lab):

![Dashboard full](docs/screenshots/dashboard-full.png)

Webhooks panel (mock modes, delivery table, replay):

![Webhooks panel](docs/screenshots/webhooks.png)

## Operations console

The frontend lives in [`frontend/`](./frontend) (React 19 + Vite 6 +
TypeScript, no UI framework). In production nginx serves the static build and
proxies `/api/*` to `api:8080`, keeping the browser same-origin.

- **Overview** — 24h settled volume, failure rate, top recipient and top
  recipients bars per tenant. Auto-refreshes every 10s; manual **Refresh**
  bypasses the Redis cache and recomputes immediately.
- **Batch ingestion** — upload a payout CSV (`external_ref`,
  `recipient_account_id`, `amount_cents`, `updated_at`) up to 100 MB, with
  client-side size, header and row-count validation (UTF-8 BOM and header
  whitespace are accepted by both client and worker), then stream live
  ingestion progress (`rows_processed`, errors, rolling throughput, elapsed
  time). Invalid rows never fail the batch; download them as an error CSV.
  Upload history is kept in `localStorage` and progress resumes after a reload.
- **Payouts explorer** — keyset-paginated table (`after` cursor, 25/50/100 rows
  per page, ascending by ID) with live status badges and failure reasons.
- **Webhooks** — per-tenant mock receiver switch (`200 OK` / `500 Error` /
  `10s Delay`, synced from the API on load and every 10s), keyset-paginated
  delivery table (newest first, 25/50/100 rows per page, server-side status
  filters), latency and attempt counts, last error, and **Replay** for the
  latest failed event per payout. Superseded failed events are labelled from
  the API's `superseded` flag and rejected by the API with `409
  EVENT_SUPERSEDED`. The `10s Delay` mode is intentionally longer than the 5s
  delivery timeout, so delayed attempts time out, retry and eventually fail
  rather than succeeding slowly.
- **Stress lab** — one-click demonstrations of the concurrency requirements:
  1. **50 concurrent opposing transfers** — 25 each way with unique idempotency
     keys, reporting success/fail counts and verifying total system balance is
     conserved.
  2. **100 simultaneous analytics refreshes** — reports wall time,
     p50/p95/p99/max latency and a latency histogram.
  3. **Webhook burst (slow vs healthy tenant)** — warns if either tenant
     already has pending events, temporarily switches one tenant to 10s delay
     (past the 5s delivery timeout, so its attempts time out and retry) and the
     other to 200 OK, uploads batches to both, and compares deliveries, pending
     events, attempts and latency in real time. The tenants' previous mock
     modes are restored when the run finishes or is stopped.

  UI stress actions issue requests with browser `Promise.all`, so browser
  per-origin connection limits apply; `./scripts/verify.sh` is the true
  full-concurrency check. Run the webhook burst from a clean/reset state so an
  existing pending backlog does not distort the comparison.

The top bar always shows the **Total System Balance**, polled every 2s, and the
active tenant switch (sidebar navigation follows the visible section).

### Frontend local development

With `api` running on `localhost:8080`:

```bash
cd frontend
npm install
npm run dev        # http://localhost:5173, proxies /api -> localhost:8080
npm run build      # tsc --noEmit && vite build
npm run typecheck  # tsc --noEmit
npm run lint       # ESLint
npm test           # Vitest unit tests
npm run preview    # serve the production build locally
```

### Backend local development

Go 1.27+ is required for host-side builds and tests (the Compose images use
`golang:1.27-alpine`). The API applies the embedded goose migrations
automatically at startup, so no manual migration step is needed.

```bash
cd backend
go test ./...
go vet ./...
go build ./...
```

Manual migration and CSV targets live in
[`backend/makefile`](./backend/makefile) (`migrate-up`, `migrate-down`,
`migrate-status`, `migrate-new name=<name>`, `generate-csv`). They use the
`goose` CLI against the Postgres host port (`54322`), so install `goose` if
you want to run them.

## Prometheus metrics

Both processes expose the same `pulsepay_*` collectors (the metrics are
registered in a shared package and incremented by whichever process handles
the operation):

```bash
curl -s http://localhost:8080/metrics  | grep '^pulsepay_'   # API
curl -s http://localhost:9091/metrics  | grep '^pulsepay_'   # worker
```

The API additionally records HTTP request counts/latency and transfer
outcomes. The worker additionally records batch ingestion (batches, rows,
row errors), settlement outcomes, webhook delivery attempts/latency, and the
pending webhook backlog gauge. To scrape both with Prometheus, target
`api:8080` and `worker:9090` inside the Compose network.

## Logging

Both processes emit structured logs via [zap](https://github.com/uber-go/zap):
JSON by default, or console. Configure with `LOG_LEVEL`
(`debug`, `info`, `warn`, `error`; default `info`) and `LOG_FORMAT`
(`json`, `console`; default `json`).

## Sample CSV files

Ready-to-upload files for exercising the console end to end:

- [`samples/demo-payouts.csv`](./samples/demo-payouts.csv) — main demo: 66 rows
  including 54 valid payouts, 3 settlement failures and 9 malformed rows for the
  error report.
- [`samples/webhook-failure.csv`](./samples/webhook-failure.csv) — 4 rows to
  upload while a tenant is in 500 Error mode, producing retries and FAILED
  events to Replay.
- [`samples/stale-update.csv`](./samples/stale-update.csv) — 5 rows with
  duplicate refs to test newer/older `updated_at` handling and idempotent
  re-upload.
- [`samples/edge-cases.csv`](./samples/edge-cases.csv) — 5 rows for fee-rounding
  boundaries and self-recipient failure (upload to FoodFast).
- [`samples/large-batch.csv`](./samples/large-batch.csv) — optional 6,000-row
  batch for multi-chunk ingestion, pagination and webhook backlog testing.

See [`samples/README.md`](./samples/README.md) for exact expected results,
timings and a step-by-step walkthrough.

## Generating large test data

[`backend/cmd/generate-payouts`](./backend/cmd/generate-payouts/main.go)
prints a 500,000-row payout CSV to stdout, mixing valid rows with deliberate
edge cases (malformed amounts/dates, duplicate refs, stale timestamps) and
recipients `alice`, `bob`, `shopkart`. With Go 1.27+ installed:

```bash
cd backend
go run ./cmd/generate-payouts > ../payouts.csv
# or: make generate-csv   (writes ../payouts.csv)
```

`payouts.csv` is gitignored. Start the stack, then upload the file through the
console or the API.

## Resetting dev data

To wipe all payouts, batches, transfers, webhook events, idempotency keys and
uploaded files, and restore the seeded account balances:

```bash
./scripts/reset-dev.sh
```

This stops the API and worker while truncating tables, resets IDs to 1, clears
the uploads volume and restarts both services (which also resets mock webhook
modes to `200 OK`; the console resyncs modes from the API within 10s). In the
browser, click **Clear history** under *Recent batches* in the Batch ingestion
panel if old local batch entries remain.

## Backend smoke test

With the stack running and otherwise idle:

```bash
./scripts/verify.sh
# or point it at another base URL:
API=http://localhost:3000/api ./scripts/verify.sh
```

It needs `docker compose`, `curl` and standard shell tools. It exercises
idempotency, 50 opposing transfers, stale-row handling, killing
the worker mid-ingestion and mid-settlement, and slow-vs-healthy tenant webhook
isolation. Note that it moves test money and generates a large webhook
backlog (50,000 payouts × 2 events); the script waits for that backlog to
drain before the slow-vs-healthy tenant step.

## Project layout

```
backend/               Go API, worker, migrations, payout/webhook/analytics packages
  cmd/api              HTTP API entrypoint
  cmd/worker           ingestion, settlement and webhook worker entrypoint
  cmd/generate-payouts 500,000-row payout CSV generator
  makefile             goose migration and CSV generation targets
frontend/              React + Vite + TypeScript operations console
  src/api.ts           Typed API client (envelope parsing, ApiError)
  src/components/      Overview, UploadPanel, PayoutsPanel, WebhooksPanel, StressPanel
  nginx.conf           Static serving + /api reverse proxy
samples/               Demo CSV files and step-by-step walkthrough
scripts/               verify.sh backend checks, reset-dev.sh data reset
docs/                  Screenshots for the README
docker-compose.yml
architecture.md
```

## API quick reference

Standard JSON responses use `{ "success": true, "data": ... }` and errors use
`{ "success": false, "error": { "code", "message" } }`. Exceptions are raw
responses: `GET /health`, the error CSV download, `GET /metrics`, and the
`POST /mock-webhook/:tenantId` receiver status.

| Method | Path | Notes |
| --- | --- | --- |
| `GET` | `/health` | Raw readiness JSON `{status,postgres,redis}`; `503` if Postgres or Redis is unavailable |
| `GET` | `/balance/total` | Sum of all account balances |
| `POST` | `/transfers` | Requires `Idempotency-Key`; `{from_account,to_account,amount_cents}` |
| `POST` | `/tenants/:id/payout-batches` | `multipart/form-data` `file`; requires `Idempotency-Key`; max 100 MB; returns `202 {id}` |
| `GET` | `/tenants/:id/payout-batches/:batchId` | Ingestion progress (`status`, `rows_processed`, `error_count`) |
| `GET` | `/tenants/:id/payout-batches/:batchId/errors` | Raw error CSV download |
| `GET` | `/tenants/:id/payouts?after=&limit=` | Keyset-paginated payouts, ascending by ID; includes `settled_at` and failure `reason` |
| `GET` | `/tenants/:id/analytics` | 24h volume, failure rate, top recipients (Redis cached); `?refresh=1` bypasses and refreshes the cache |
| `GET` | `/tenants/:id/webhook-events?status=&after=&limit=` | Keyset-paginated events, newest first, optional status filter; each event includes `superseded` |
| `POST` | `/tenants/:id/webhook-events/:eventId/replay` | Requeue the latest failed event per payout; `409 EVENT_SUPERSEDED` / `EVENT_NOT_FAILED` when not replayable |
| `GET` | `/mock-webhook/:tenantId/mode` | Read mock receiver mode (defaults to `ok`) |
| `PUT` | `/mock-webhook/:tenantId/mode` | Set mock receiver mode: `ok`, `error`, `delay` |
| `GET` | `/metrics` | Prometheus metrics (API process; worker exposes its own on port `9090`) |

Tenant-scoped endpoints, including mock-mode management, return
`404 TENANT_NOT_FOUND` for an unknown tenant/account ID.
