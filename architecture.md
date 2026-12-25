# PulsePay Architecture

A Go API and a single Go worker, with PostgreSQL as the source of truth and
the work queue. Redis caches analytics.

## Key decisions
- **Money:** balances change inside database transactions. Transfers lock
  accounts in ID order to avoid deadlocks; a CHECK constraint blocks overdrafts.
- **Fee:** the 1% platform fee is taken out of the payout amount.
- **Idempotency:** transfers and uploads commit the key with the work. Only
  successes are stored. Keys do not expire. Replay and mock mode take no key.
- **Ingestion:** the CSV is streamed to a shared volume and read in 5,000-row
  chunks. Rows and progress commit together.
- **Stale data:** `(tenant_id, external_ref)` is unique. Only a newer row can
  change a payout, and only while it is unpaid.
- **Webhooks:** events are saved with the state change, signed with
  HMAC-SHA256, and sent concurrently per tenant. Timeout is 5s, with 5 attempts
  and exponential backoff, then FAILED until replayed.
- **Reads:** keyset pagination; analytics cached in Redis, with concurrent
  misses sharing one load.

## If the worker is force-killed
- **Ingestion** resumes from the last committed chunk.
- **Settlement** rolls back any unfinished transaction and retries it.
- **Webhooks** may be sent twice (at-least-once). Receivers should
  de-duplicate on `X-PulsePay-Event-ID`.

Tested by killing the worker during ingestion and settlement of 50,000 rows:
every payout settled, with one debit each.

## Limitations
- A retried CREATED event can arrive after SETTLED. Receivers must not move
  status backwards; the mock receiver does not yet enforce or check this.
- One worker only. Pagination relies on a single ingester inserting IDs in order.
- A crash during upload can leave an unused file behind.

## What breaks first at 100x
1. **Webhook throughput:** each tenant sends one small batch at a time, so large
   uploads build a long backlog.
2. **Fee escrow row:** every settlement updates it. Shard it or post fees in bulk.
3. **Single worker:** needs job claiming with `SKIP LOCKED` before scaling out.
4. **Analytics and table growth:** pre-aggregate totals, partition and expire
   old events and keys.