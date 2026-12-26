# Sample CSV files

Ready-to-upload payout batches for exercising every part of the console. The
header must contain these four columns in order; a UTF-8 BOM and surrounding
whitespace around header column names are tolerated:

```
external_ref,recipient_account_id,amount_cents,updated_at
```

Start from a clean database with `./scripts/reset-dev.sh` before a full demo.
That restores the seeded balances and clears payouts, batches, webhook events
and uploaded files.

| File | Rows | What it is for |
| --- | --- | --- |
| `demo-payouts.csv` | 66 | Main demo: valid payouts, settlement failures and malformed rows for the error report |
| `webhook-failure.csv` | 4 | Upload while a tenant is in **500 Error** mode to produce retries and FAILED events for **Replay** |
| `stale-update.csv` | 5 | Duplicate refs exercising newer/older `updated_at` handling and idempotent re-upload |
| `edge-cases.csv` | 5 | Fee rounding boundaries and a self-recipient failure (upload to FoodFast) |
| `large-batch.csv` | 6,000 | Optional: multi-chunk ingestion, pagination and webhook backlog |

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
  - The table polls every 3s, so rows appear without clicking Refresh. The
    explorer is ascending by ID (oldest first); new rows beyond page 1 appear
    on later pages.
- **Analytics (Overview):** manual **Refresh** calls `?refresh=1` and recomputes
  immediately, bypassing the Redis cache. Auto-refresh polls every 10s and
  otherwise returns the cached snapshot until the cache TTL expires.
  - 24h settled volume: **$873.08** (gross amount of the 54 settled payouts)
  - Failure rate: **5.263%** (3 failed ÷ 57 payouts)
  - Top recipients: **bob $613.62**, **alice $259.46**
- **Webhooks:** 114 events total (2 per payout: `CREATED` then `SETTLED` or
  `FAILED`). The table is keyset-paginated, newest first, with 25/50/100 rows
  per page; at 25 rows/page that is **5 pages** (25, 25, 25, 25, 14). Failed
  payout events carry `status: FAILED` in the payload and
  `reason: invalid_recipient` / `insufficient_balance`, but their delivery
  status is still `DELIVERED` while the mock receiver is in **200 OK** mode.
  Use the **Failed**, **Delivered** and **Pending** tabs to filter delivery
  status server-side; the tab counts reflect the latest 100 events.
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

Run this on a clean database or at least with no large pending webhook backlog.

1. Make sure the tenant you will use is on **200 OK**.
2. In **Webhooks → Mock receiver modes**, switch that tenant to **500 Error**.
3. Upload `webhook-failure.csv` to that tenant from **Batch ingestion**.
4. The batch completes with 4 payouts and 8 events (a `CREATED` and `SETTLED`
   event per payout). Webhooks are delivered strictly in order per payout: only
   the oldest `PENDING` event is eligible, so each `CREATED` event retries 5
   times with exponential backoff (2s, 4s, 8s, 16s) and becomes `FAILED` after
   roughly 30s; only then does that payout's `SETTLED` event start retrying.
   Expect all 8 events to reach `FAILED` with last error
   `endpoint returned 500` after roughly **60–65s**.
5. Switch the tenant back to **200 OK**.
6. In the webhook table open the **Failed** tab. Replay the **latest** event for
   each payout — the `SETTLED` event (newer ID). Each returns `202`, and with
   the mock receiver healthy the replayed event becomes `DELIVERED` within a
   couple of seconds.
7. The older `CREATED` events remain `FAILED`. They are **superseded** by the
   newer `SETTLED` event, so the console shows a **Superseded** badge instead
   of a Replay button. Calling the replay API directly on one returns
   `409 EVENT_SUPERSEDED`; replaying an event that is not `FAILED` returns
   `409 EVENT_NOT_FAILED`.

## 3. Stale and duplicate rows — `stale-update.csv`

Upload either tenant from a clean state (or after the main demo). It contains
duplicate refs with different timestamps:

- `stale-0001`: 100 at `10:00`, then 200 at `09:00` — the later row is older
  and is ignored → payout stays **100**.
- `stale-0002`: 300 at `09:00`, then 400 at `10:00` — the newer row updates the
  still-unpaid payout → payout becomes **400**.
- `stale-0003`: 500 at `10:00` → payout **500**.

Expected:

- Batch monitor: `COMPLETED`, **5 rows processed**, **0 errors**.
- Payouts: **3 payouts**, amounts **100 / 400 / 500 cents**, all settle.
- Each payout has two events (`CREATED` + `SETTLED`) → **6 new events** total.
- Re-upload the exact same file: another `COMPLETED` batch with 5 processed /
  0 errors, but **no new payouts or webhook events** (same refs and timestamps).

## 4. Fee rounding and self-recipient — `edge-cases.csv`

Upload this file to **FoodFast**. It checks whole-cent fee rounding and the
rule that a tenant cannot pay itself:

| Ref | Recipient | Amount | Settlement |
| --- | --- | ---: | --- |
| `edge-fee-0001` | `alice` | 1¢ | settled, fee 0¢, alice gets 1¢ |
| `edge-fee-0002` | `bob` | 99¢ | settled, fee 0¢, bob gets 99¢ |
| `edge-fee-0003` | `alice` | 100¢ | settled, fee 1¢, alice gets 99¢ |
| `edge-fee-0004` | `bob` | 101¢ | settled, fee 1¢, bob gets 100¢ |
| `edge-self-0001` | `foodfast` | 500¢ | `FAILED`, `invalid_recipient` |

Expected:

- Batch monitor: `COMPLETED`, **5 rows processed**, **0 errors**.
- Payouts: **4 `SETTLED`**, **1 `FAILED`**; `platform_fee_escrow` increases by
  **2¢** in total.
- **10 events** total after settlement.
- If run on its own clean database: analytics volume **$3.01**, failure rate
  **20%**, top recipients `bob $2.00`, `alice $1.01` (gross settled amounts).
- On **ShopKart**, `edge-self-0001` would not be a self-recipient because the
  recipient is `foodfast` (a different valid account), so use FoodFast for this
  check.

## 5. Optional large ingestion — `large-batch.csv`

6,000 valid rows for `alice`/`bob` ($1.00–$10.00 each), sized to cross the
worker's 5,000-row chunk boundary.

- Ingestion takes roughly 1–3 seconds with 0 errors; the progress bar and
  throughput update live.
- All 6,000 payouts settle within a few seconds.
- Each payout emits 2 webhook events, so **12,000 events** are queued for that
  tenant. The worker drains up to 25 deliveries concurrently per tenant, so
  the mock receiver may clear them quickly; use the Webhooks panel's keyset
  pagination and status filters to inspect the history either way.
- If you want a deliberately deep pending backlog for the slow-vs-healthy
  stress test, run the stress lab from a clean state and avoid combining it
  with an existing backlog. The stress lab warns when pending events already
  exist and restores each tenant's previous mock mode after the burst. The
  slow mode's 10s delay exceeds the 5s delivery timeout, so its attempts time
  out and retry instead of succeeding slowly.
- Run `./scripts/reset-dev.sh` afterwards to clear the backlog.

## Regenerating files

Refs are deterministic (`demo-0001`, `webhook-fail-0001`, `stale-0001`,
`edge-fee-0001`, `large-00001`). If you want a fresh copy with new refs after a
previous upload without resetting the database, replace the ref prefix or
append a suffix to every `external_ref` while keeping the header and timestamps
unchanged.
