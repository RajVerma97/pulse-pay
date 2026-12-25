# Sample CSV files

Ready-to-upload payout batches for exercising every part of the console. The
header must be exactly:

```
external_ref,recipient_account_id,amount_cents,updated_at
```

Start from a clean database with `./scripts/reset-dev.sh` before a full demo.

| File | Rows | What it is for |
| --- | --- | --- |
| `demo-payouts.csv` | 66 | Main demo: valid payouts, settlement failures and malformed rows for the error report |
| `webhook-failure.csv` | 4 | Upload while a tenant is in **500 Error** mode to produce retries and FAILED events for **Replay** |
| `large-batch.csv` | 6,000 | Optional: visible multi-chunk ingestion, throughput and webhook backlog |

## 1. Main demo — `demo-payouts.csv`

Upload it from **Batch ingestion** for either FoodFast or ShopKart. All
recipients are `alice` or `bob`, so the same file works for both tenants.

### What is inside

- **54 valid payouts** (`demo-0001` … `demo-0054`): alternating `alice` and
  `bob`, amounts from $0.55 to $64.00, timestamps `2026-12-25T09:00:00Z`.
- **3 rows that ingest cleanly but fail at settlement**:
  - `demo-invalid-recipient` → recipient `ghost` does not exist → payout
    `FAILED`, reason `invalid_recipient`.
  - `demo-escrow-recipient` → recipient `platform_fee_escrow` is not allowed →
    payout `FAILED`, reason `invalid_recipient`.
  - `demo-insufficient-funds` → `999999999` cents exceeds the tenant wallet →
    payout `FAILED`, reason `insufficient_balance`.
- **9 malformed rows** (rows 58–66 of the data, rejected during ingestion):
  - 3 and 5 columns instead of 4 (2 rows)
  - missing `external_ref` (1 row)
  - missing `recipient_account_id` (1 row)
  - non-numeric, zero and negative `amount_cents` (3 rows)
  - non-RFC3339 `updated_at` (`yesterday` and a space-separated timestamp) (2 rows)

### Expected results

- **Batch monitor:** `COMPLETED`, **66 rows processed**, **9 errors**. Progress
  bar and elapsed time update while the worker ingests; throughput is computed
  from live polls.
- **Error CSV download:** 10 lines (header `row_number,raw_row,reason` + 9 error
  rows, numbered 58–66) with reasons `expected 4 columns`,
  `missing external_ref or recipient`, `invalid amount_cents`,
  `invalid updated_at`.
- **Payouts explorer:** **57 payouts** → at 25 rows/page there are **3 pages**
  (25, 25, 7). Use **Next** / **Previous** and change **Rows per page** to test
  keyset pagination.
  - **54 `SETTLED`**
  - **3 `FAILED`**: IDs 55–57 (`demo-invalid-recipient`,
    `demo-escrow-recipient`, `demo-insufficient-funds`).
  - The table syncs automatically every 3s, so rows appear without clicking
    Refresh.
- **Analytics (Overview):** wait up to 10s for the Redis cache TTL, or click
  **Refresh**.
  - 24h settled volume: **$873.08** (gross amount of the 54 settled payouts)
  - Failure rate: **5.263%** (3 failed ÷ 57 payouts)
  - Top recipients: **bob $613.62**, **alice $259.46**
- **Webhooks:** 114 events total (2 per payout: `CREATED` then `SETTLED` or
  `FAILED`); the panel shows the latest 100. Failed-payout events carry
  `reason: invalid_recipient` / `insufficient_balance`. All of them deliver to
  the mock receiver while it is in **200 OK** mode. Use the **Failed**,
  **Delivered** and **Pending** tabs to filter server-side.
- **Total System Balance:** still **$1,500,000.00** — money only moved between
  wallets: tenants paid $873.08, recipients received $864.53 net, and
  `platform_fee_escrow` collected **$8.55** (1% per settled payout, rounded
  down to whole cents).

> Note: `updated_at` is fixed in this file, so uploading the exact same file
> again to the same tenant creates a new batch and logs the same 9 malformed
> rows, but creates **no new payouts or webhook events** (unique
> `(tenant_id, external_ref)` plus stale timestamp). That is expected
> idempotent/stale handling — run `./scripts/reset-dev.sh`, edit the refs, or
> upload to the other tenant to get fresh payouts.

## 2. Webhook failure + Replay — `webhook-failure.csv`

1. Make sure the tenant you will use is on **200 OK** and the database is clean
   (or at least has no large pending webhook backlog).
2. In **Webhooks → Mock receiver modes**, switch that tenant to **500 Error**.
3. Upload `webhook-failure.csv` to that tenant from **Batch ingestion**.
4. The batch completes with 4 payouts and 8 events. Each event is retried 5
   times with exponential backoff (2s, 4s, 8s, 16s), so after roughly **30–35s**
   all 8 events move from `PENDING` to `FAILED` with last error
   `endpoint returned 500`.
5. Switch the tenant back to **200 OK**.
6. In the webhook table open the **Failed** tab, click **Replay** on an event
   (or all of them). The API returns `202`, and with the mock receiver healthy
   the replayed events become `DELIVERED` within a couple of seconds.

## 3. Optional large ingestion — `large-batch.csv`

6,000 valid rows for `alice`/`bob` ($1.00–$10.00 each), sized to cross the
worker's 5,000-row chunk boundary.

- Ingestion takes roughly 1–3 seconds with 0 errors; the progress bar and
  throughput update live.
- All 6,000 payouts settle within a few seconds.
- Each payout emits 2 webhook events, so **12,000 events** are queued for that
  tenant. The mock receiver delivers roughly 8–10 events/second, so expect a
  long `PENDING` backlog (seen in the Webhooks panel and in the Stress Lab's
  slow-tenant card). This is the backend's documented webhook-throughput
  bottleneck, not a frontend failure.
- Run `./scripts/reset-dev.sh` afterwards to clear the backlog.

## Regenerating files

Refs are deterministic (`demo-0001`, `webhook-fail-0001`, `large-00001`). If
you want a fresh copy with new refs after a previous upload without resetting
the database, replace the ref prefix or append a suffix to every
`external_ref` while keeping the header and timestamps unchanged.
