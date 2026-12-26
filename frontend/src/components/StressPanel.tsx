import { useRef, useState } from 'react'
import {
  Activity,
  ArrowLeftRight,
  CircleCheck,
  Clock,
  FlaskConical,
  Gauge,
  Play,
  Square,
  TriangleAlert,
  Webhook,
} from 'lucide-react'
import {
  createTransfer,
  getAnalytics,
  getTotalBalance,
  listWebhookEvents,
  uploadBatch,
} from '../api'
import {
  cx,
  formatElapsed,
  formatLatency,
  formatMoney,
  formatNumber,
  newIdempotencyKey,
  percentile,
  sleep,
} from '../format'
import type { MockMode, TenantId, WebhookEvent } from '../types'
import { MOCK_MODE_LABELS, TENANTS, tenantName } from '../types'
import type { ToastTone } from './Toasts'
import { Badge, SectionHeader, Spinner } from './ui'

const ACCOUNTS = ['foodfast', 'shopkart', 'alice', 'bob'] as const
type AccountId = (typeof ACCOUNTS)[number]

const CSV_HEADER = 'external_ref,recipient_account_id,amount_cents,updated_at'

interface TransferResult {
  ok: number
  failed: number
  elapsedMs: number
  balanceBefore: number | null
  balanceAfter: number | null
  errors: string[]
}

interface AnalyticsBurstResult {
  success: number
  failed: number
  wallMs: number
  min: number
  max: number
  p50: number
  p95: number
  p99: number
  histogram: number[]
  errorSample: string | null
}

interface BurstTenantSummary {
  tenant: TenantId
  batchId: number
  expected: number
  seen: number
  delivered: number
  pending: number
  failed: number
  avgLatencyMs: number | null
  maxAttempts: number
}

interface BurstResult {
  runId: string
  rows: number
  healthy: BurstTenantSummary
  slow: BurstTenantSummary
}

function buildHistogram(values: number[], buckets = 12): number[] {
  const counts = Array<number>(buckets).fill(0)
  if (values.length === 0) return counts
  const min = values[0]
  const max = values[values.length - 1]
  const span = max - min || 1
  for (const value of values) {
    const index = Math.min(buckets - 1, Math.floor(((value - min) / span) * buckets))
    counts[index]++
  }
  return counts
}

function summarizeBurstEvents(
  tenant: TenantId,
  batchId: number,
  expected: number,
  prefix: string,
  events: WebhookEvent[],
): BurstTenantSummary {
  const mine = events.filter(
    (e) =>
      typeof e.payload?.external_ref === 'string' &&
      e.payload.external_ref.startsWith(prefix),
  )
  let delivered = 0
  let failed = 0
  let maxAttempts = 0
  const latencies: number[] = []
  for (const event of mine) {
    if (event.status === 'DELIVERED') {
      delivered++
      if (typeof event.latency_ms === 'number') latencies.push(event.latency_ms)
    } else if (event.status === 'FAILED') {
      failed++
    }
    if (event.attempts > maxAttempts) maxAttempts = event.attempts
  }
  const seen = mine.length
  const pending = Math.max(0, seen - delivered - failed)
  const avgLatencyMs = latencies.length
    ? latencies.reduce((sum, v) => sum + v, 0) / latencies.length
    : null
  return {
    tenant,
    batchId,
    expected,
    seen,
    delivered,
    pending,
    failed,
    avgLatencyMs,
    maxAttempts,
  }
}

function BurstColumn({ role, summary }: { role: 'healthy' | 'slow'; summary: BurstTenantSummary }) {
  const isHealthy = role === 'healthy'
  const pct =
    summary.expected > 0 ? Math.min(100, (summary.seen / summary.expected) * 100) : 0
  return (
    <div className={cx('burst-col', `burst-col--${role}`)}>
      <div className="burst-col__head">
        <div className="burst-col__tenant">
          <span className={cx('role-dot', isHealthy ? 'role-dot--ok' : 'role-dot--warn')} />
          <div>
            <strong>{tenantName(summary.tenant)}</strong>
            <span>{isHealthy ? 'Healthy · 200 OK' : 'Slow · 10s delay (times out)'}</span>
          </div>
        </div>
        <Badge tone={isHealthy ? 'success' : 'warning'}>
          {isHealthy ? 'healthy' : 'slow'}
        </Badge>
      </div>
      <div className="burst-col__batch mono">
        batch #{summary.batchId} · {summary.seen}/{summary.expected} events seen
      </div>
      <div className="burst-stats">
        <div>
          <span>Delivered</span>
          <strong className="mono text-success">{summary.delivered}</strong>
        </div>
        <div>
          <span>Pending</span>
          <strong className="mono text-warning">{summary.pending}</strong>
        </div>
        <div>
          <span>Failed</span>
          <strong className={cx('mono', summary.failed > 0 && 'text-danger')}>
            {summary.failed}
          </strong>
        </div>
        <div>
          <span>Avg latency</span>
          <strong className="mono">{formatLatency(summary.avgLatencyMs)}</strong>
        </div>
      </div>
      <div className="progress progress--thin" aria-hidden="true">
        <div className="progress__fill" style={{ width: `${pct}%` }} />
      </div>
      <div className="burst-col__foot">
        <span>
          Max attempts: <strong className="mono">{summary.maxAttempts}</strong>
        </span>
        {!isHealthy && summary.pending > 0 && summary.maxAttempts > 0 ? (
          <span>retrying with backoff</span>
        ) : null}
        {!isHealthy && summary.pending > 0 && summary.maxAttempts === 0 ? (
          <span>queued for delivery</span>
        ) : null}
        {isHealthy && summary.expected > 0 && summary.delivered >= summary.expected ? (
          <span>all events delivered</span>
        ) : null}
      </div>
    </div>
  )
}

interface StressPanelProps {
  tenant: TenantId
  mockModes: Record<TenantId, MockMode>
  updateMockMode: (
    tenant: TenantId,
    mode: MockMode,
    options?: { silent?: boolean },
  ) => Promise<void>
  onActivity: () => void
  pushToast: (message: string, tone?: ToastTone) => void
}

export function StressPanel({
  tenant,
  mockModes,
  updateMockMode,
  onActivity,
  pushToast,
}: StressPanelProps) {
  // ---- 1. 50 concurrent opposing transfers ----
  const [fromAccount, setFromAccount] = useState<AccountId>('foodfast')
  const [toAccount, setToAccount] = useState<AccountId>('shopkart')
  const [amountInput, setAmountInput] = useState('100')
  const [transferRunning, setTransferRunning] = useState(false)
  const [transferProgress, setTransferProgress] = useState(0)
  const [transferResult, setTransferResult] = useState<TransferResult | null>(null)

  const parsedAmount = Number(amountInput)
  const amountValid = Number.isInteger(parsedAmount) && parsedAmount > 0
  const accountsValid = fromAccount !== toAccount
  const transferValidation = !accountsValid
    ? 'Choose two different accounts.'
    : !amountValid
      ? 'Amount must be a positive whole number of cents.'
      : null

  async function runTransfers() {
    if (transferRunning || transferValidation) return
    setTransferRunning(true)
    setTransferResult(null)
    setTransferProgress(0)
    const started = performance.now()
    const before = await getTotalBalance()
      .then((r) => r.total_balance_cents)
      .catch(() => null)

    const runToken = `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`
    let ok = 0
    let failed = 0
    let done = 0
    const errors = new Set<string>()

    const requests: Array<Promise<void>> = []
    for (let i = 0; i < 50; i++) {
      const forward = i % 2 === 0
      const from = forward ? fromAccount : toAccount
      const to = forward ? toAccount : fromAccount
      requests.push(
        createTransfer(`stress-${runToken}-${i}`, from, to, parsedAmount)
          .then(() => {
            ok++
          })
          .catch((err: unknown) => {
            failed++
            errors.add(err instanceof Error ? err.message : 'transfer failed')
          })
          .finally(() => {
            done++
            setTransferProgress(done)
          }),
      )
    }
    await Promise.all(requests)
    const after = await getTotalBalance()
      .then((r) => r.total_balance_cents)
      .catch(() => null)
    const elapsedMs = performance.now() - started
    setTransferResult({
      ok,
      failed,
      elapsedMs,
      balanceBefore: before,
      balanceAfter: after,
      errors: [...errors],
    })
    setTransferRunning(false)
    onActivity()
    pushToast(
      failed === 0
        ? `50 concurrent transfers completed in ${formatElapsed(elapsedMs)}`
        : `${ok}/50 transfers succeeded — check the error details`,
      failed === 0 ? 'success' : 'error',
    )
  }

  // ---- 2. 100 simultaneous analytics refreshes ----
  const [analyticsRunning, setAnalyticsRunning] = useState(false)
  const [analyticsResult, setAnalyticsResult] = useState<AnalyticsBurstResult | null>(null)

  async function runAnalyticsBurst() {
    if (analyticsRunning) return
    setAnalyticsRunning(true)
    setAnalyticsResult(null)
    const started = performance.now()
    const durations: number[] = []
    let failed = 0
    let errorSample: string | null = null

    await Promise.all(
      Array.from({ length: 100 }, async () => {
        const t0 = performance.now()
        try {
          await getAnalytics(tenant)
          durations.push(performance.now() - t0)
        } catch (err: unknown) {
          failed++
          if (!errorSample) {
            errorSample = err instanceof Error ? err.message : 'request failed'
          }
        }
      }),
    )

    const wallMs = performance.now() - started
    const sorted = [...durations].sort((a, b) => a - b)
    setAnalyticsResult({
      success: durations.length,
      failed,
      wallMs,
      min: sorted[0] ?? 0,
      max: sorted[sorted.length - 1] ?? 0,
      p50: percentile(sorted, 50),
      p95: percentile(sorted, 95),
      p99: percentile(sorted, 99),
      histogram: buildHistogram(sorted, 12),
      errorSample,
    })
    setAnalyticsRunning(false)
    onActivity()
    pushToast(
      failed === 0
        ? `100 concurrent analytics reads finished in ${formatElapsed(wallMs)}`
        : `${durations.length}/100 analytics reads succeeded`,
      failed === 0 ? 'success' : 'error',
    )
  }

  // ---- 3. Webhook burst across a slow and a healthy tenant ----
  const [slowTenant, setSlowTenant] = useState<TenantId>('foodfast')
  const [healthyTenant, setHealthyTenant] = useState<TenantId>('shopkart')
  const [burstRows, setBurstRows] = useState(10)
  const [burstRunning, setBurstRunning] = useState(false)
  const [burstStage, setBurstStage] = useState('')
  const [burstError, setBurstError] = useState<string | null>(null)
  const [burstWarning, setBurstWarning] = useState<string | null>(null)
  const [burstResult, setBurstResult] = useState<BurstResult | null>(null)
  const burstCancelRef = useRef(false)

  async function runWebhookBurst() {
    if (burstRunning) return
    if (slowTenant === healthyTenant) {
      pushToast('Pick two different tenants for the burst', 'error')
      return
    }
    setBurstRunning(true)
    setBurstResult(null)
    setBurstError(null)
    setBurstWarning(null)
    setBurstStage('Checking for an existing webhook backlog…')
    burstCancelRef.current = false

    const runId = `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`
    const prefixFor = (t: TenantId) => `burst-${runId}-${t}-`
    const modePlan: Array<{ tenant: TenantId; target: MockMode; previous: MockMode }> = [
      { tenant: slowTenant, target: 'delay', previous: mockModes[slowTenant] },
      { tenant: healthyTenant, target: 'ok', previous: mockModes[healthyTenant] },
    ]
    const touched: Array<{ tenant: TenantId; previous: MockMode }> = []

    try {
      const pendingChecks = await Promise.all(
        modePlan.map(({ tenant: target }) =>
          listWebhookEvents(target, { status: 'PENDING', limit: 1 }),
        ),
      )
      const backlog = modePlan
        .filter((_, index) => pendingChecks[index].length > 0)
        .map(({ tenant: target }) => target)
      if (backlog.length > 0) {
        const names = backlog.map(tenantName).join(' and ')
        setBurstWarning(
          `Pending webhook backlog on ${names} — older events may delay this burst. Wait for it to drain or run ./scripts/reset-dev.sh first.`,
        )
        pushToast(
          `Webhook backlog detected on ${names} — burst timings may be skewed`,
          'info',
        )
      }

      setBurstStage('Configuring mock endpoint modes…')
      const modeResults = await Promise.allSettled(
        modePlan.map(async (entry) => {
          await updateMockMode(entry.tenant, entry.target, { silent: true })
          touched.push({ tenant: entry.tenant, previous: entry.previous })
        }),
      )
      const failedMode = modeResults.find((result) => result.status === 'rejected')
      if (failedMode?.status === 'rejected') throw failedMode.reason
      pushToast(
        `Modes set — ${tenantName(slowTenant)} → 10s delay (times out), ${tenantName(healthyTenant)} → 200 OK`,
        'success',
      )

      setBurstStage('Uploading burst batches…')
      const updatedAt = new Date().toISOString()
      const makeBatch = (t: TenantId) => {
        const lines = [CSV_HEADER]
        for (let i = 0; i < burstRows; i++) {
          lines.push(
            `${prefixFor(t)}${i},${i % 2 === 0 ? 'alice' : 'bob'},100,${updatedAt}`,
          )
        }
        const file = new File([`${lines.join('\n')}\n`], `burst-${t}.csv`, {
          type: 'text/csv',
        })
        return uploadBatch(t, file, newIdempotencyKey(`stress-burst-${runId}-${t}`))
      }

      const [slowUpload, healthyUpload] = await Promise.all([
        makeBatch(slowTenant),
        makeBatch(healthyTenant),
      ])

      const expected = burstRows * 2
      setBurstStage('Monitoring webhook deliveries…')
      const startedAt = Date.now()
      let slowState: BurstTenantSummary = {
        tenant: slowTenant,
        batchId: slowUpload.id,
        expected,
        seen: 0,
        delivered: 0,
        pending: 0,
        failed: 0,
        avgLatencyMs: null,
        maxAttempts: 0,
      }
      let healthyState: BurstTenantSummary = {
        tenant: healthyTenant,
        batchId: healthyUpload.id,
        expected,
        seen: 0,
        delivered: 0,
        pending: 0,
        failed: 0,
        avgLatencyMs: null,
        maxAttempts: 0,
      }
      setBurstResult({ runId, rows: burstRows, healthy: healthyState, slow: slowState })

      while (!burstCancelRef.current && Date.now() - startedAt < 30_000) {
        const [slowEvents, healthyEvents] = await Promise.all([
          listWebhookEvents(slowTenant),
          listWebhookEvents(healthyTenant),
        ])
        if (burstCancelRef.current) break
        slowState = summarizeBurstEvents(
          slowTenant,
          slowUpload.id,
          expected,
          prefixFor(slowTenant),
          slowEvents,
        )
        healthyState = summarizeBurstEvents(
          healthyTenant,
          healthyUpload.id,
          expected,
          prefixFor(healthyTenant),
          healthyEvents,
        )
        setBurstResult({ runId, rows: burstRows, healthy: healthyState, slow: slowState })
        const elapsed = Date.now() - startedAt
        if (
          healthyState.delivered >= expected &&
          (slowState.maxAttempts >= 1 || elapsed > 15_000)
        ) {
          break
        }
        await sleep(1000)
      }

      onActivity()
      if (burstCancelRef.current) {
        pushToast('Burst monitoring stopped', 'info')
      } else {
        pushToast(
          `Burst done — ${tenantName(healthyTenant)} delivered ${healthyState.delivered}/${expected}, ${tenantName(slowTenant)} has ${slowState.pending} pending`,
          healthyState.delivered >= expected ? 'success' : 'info',
        )
      }
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : 'Webhook burst failed'
      setBurstError(message)
      pushToast(`Webhook burst failed: ${message}`, 'error')
    } finally {
      if (touched.length > 0) {
        setBurstStage('Restoring mock endpoint modes…')
        const restoreResults = await Promise.allSettled(
          touched.map(({ tenant: target, previous }) =>
            updateMockMode(target, previous, { silent: true }),
          ),
        )
        const failures = touched.filter(
          (_, index) => restoreResults[index].status === 'rejected',
        )
        if (failures.length > 0) {
          pushToast(
            `Could not restore mock mode for ${failures
              .map(({ tenant: target }) => tenantName(target))
              .join(' and ')}`,
            'error',
          )
        } else {
          pushToast(
            `Mock modes restored — ${touched
              .map(
                ({ tenant: target, previous }) =>
                  `${tenantName(target)} → ${MOCK_MODE_LABELS[previous]}`,
              )
              .join(', ')}`,
            'info',
          )
        }
      }
      setBurstRunning(false)
      setBurstStage('')
    }
  }

  const analyticsHistMax = analyticsResult
    ? Math.max(...analyticsResult.histogram, 1)
    : 1

  return (
    <section id="stress" className="section">
      <SectionHeader
        eyebrow="04 · Stress lab"
        title="Concurrency & isolation controls"
        description="Fire the same load patterns described in the brief and watch the invariants hold: transfers never double-spend, total system balance is conserved, analytics stays fast under refresh storms, and a slow webhook endpoint never blocks a healthy tenant."
      />

      <div className="stress-grid">
        {/* 1. Transfers */}
        <article className="card stress-card">
          <div className="stress-card__head">
            <span className="stress-card__icon stress-card__icon--teal">
              <ArrowLeftRight size={18} />
            </span>
            <div>
              <h3>50 opposing transfers</h3>
              <p>
                Fires 25 transfers each way at the same instant. Every request carries a
                unique <code>Idempotency-Key</code>.
              </p>
            </div>
          </div>

          <div className="stress-form">
            <div className="form-row form-row--two">
              <label className="field">
                <span className="field__label">From account</span>
                <select
                  className="select"
                  value={fromAccount}
                  disabled={transferRunning}
                  onChange={(e) => setFromAccount(e.target.value as AccountId)}
                >
                  {ACCOUNTS.map((account) => (
                    <option value={account} key={account}>
                      {account}
                    </option>
                  ))}
                </select>
              </label>
              <label className="field">
                <span className="field__label">To account</span>
                <select
                  className="select"
                  value={toAccount}
                  disabled={transferRunning}
                  onChange={(e) => setToAccount(e.target.value as AccountId)}
                >
                  {ACCOUNTS.map((account) => (
                    <option value={account} key={account}>
                      {account}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            <label className="field">
              <span className="field__label">Amount per transfer (cents)</span>
              <div className="input-wrap">
                <input
                  className="input mono"
                  type="number"
                  min={1}
                  step={1}
                  inputMode="numeric"
                  value={amountInput}
                  disabled={transferRunning}
                  onChange={(e) => setAmountInput(e.target.value)}
                />
                <span className="input-wrap__suffix mono">
                  {amountValid ? `= ${formatMoney(parsedAmount)}` : 'cents'}
                </span>
              </div>
            </label>
            {transferValidation ? (
              <div className="field-error">
                <TriangleAlert size={13} />
                {transferValidation}
              </div>
            ) : null}
          </div>

          <button
            type="button"
            className="btn btn--primary btn--block"
            onClick={() => void runTransfers()}
            disabled={transferRunning || Boolean(transferValidation)}
          >
            {transferRunning ? <Spinner size={14} /> : <Play size={14} />}
            {transferRunning ? 'Transfers in flight…' : 'Run 50 concurrent transfers'}
          </button>

          {transferRunning ? (
            <div className="stress-progress">
              <div className="progress progress--active progress--thin">
                <div
                  className="progress__fill"
                  style={{ width: `${(transferProgress / 50) * 100}%` }}
                />
              </div>
              <span className="mono">{transferProgress}/50 completed</span>
            </div>
          ) : null}

          {transferResult ? (
            <div className="result-box">
              <div className="result-metrics">
                <div>
                  <span>Succeeded</span>
                  <strong className="mono text-success">{transferResult.ok}</strong>
                </div>
                <div>
                  <span>Failed</span>
                  <strong
                    className={cx(
                      'mono',
                      transferResult.failed > 0 && 'text-danger',
                    )}
                  >
                    {transferResult.failed}
                  </strong>
                </div>
                <div>
                  <span>Elapsed</span>
                  <strong className="mono">
                    {formatElapsed(transferResult.elapsedMs)}
                  </strong>
                </div>
              </div>
              {transferResult.balanceBefore !== null &&
              transferResult.balanceAfter !== null ? (
                <div
                  className={cx(
                    'invariant',
                    transferResult.balanceBefore === transferResult.balanceAfter
                      ? 'invariant--ok'
                      : 'invariant--bad',
                  )}
                >
                  {transferResult.balanceBefore === transferResult.balanceAfter ? (
                    <CircleCheck size={14} />
                  ) : (
                    <TriangleAlert size={14} />
                  )}
                  <span>
                    Total balance{' '}
                    {transferResult.balanceBefore === transferResult.balanceAfter
                      ? 'unchanged'
                      : 'changed'}{' '}
                    · {formatMoney(transferResult.balanceBefore)} →{' '}
                    {formatMoney(transferResult.balanceAfter)}
                  </span>
                </div>
              ) : null}
              {transferResult.errors.length > 0 ? (
                <ul className="error-list">
                  {transferResult.errors.slice(0, 3).map((message) => (
                    <li key={message}>{message}</li>
                  ))}
                </ul>
              ) : null}
            </div>
          ) : !transferRunning ? (
            <div className="stress-placeholder">
              Run to check success/failure counts, elapsed time, and the total-balance
              invariant.
            </div>
          ) : null}
        </article>

        {/* 2. Analytics storm */}
        <article className="card stress-card">
          <div className="stress-card__head">
            <span className="stress-card__icon stress-card__icon--sky">
              <Gauge size={18} />
            </span>
            <div>
              <h3>100 analytics refreshes</h3>
              <p>
                Fires 100 simultaneous <code>GET /analytics</code> calls for{' '}
                <strong>{tenantName(tenant)}</strong>. Redis single-flight coalesces cache
                misses.
              </p>
            </div>
          </div>

          <div className="stress-facts">
            <div className="fact-chip">
              <Activity size={13} />
              <span>Reads: 100 concurrent</span>
            </div>
            <div className="fact-chip">
              <Clock size={13} />
              <span>Cache: Redis + single-flight</span>
            </div>
          </div>

          <button
            type="button"
            className="btn btn--primary btn--block"
            onClick={() => void runAnalyticsBurst()}
            disabled={analyticsRunning}
          >
            {analyticsRunning ? <Spinner size={14} /> : <Play size={14} />}
            {analyticsRunning ? 'Refreshing dashboards…' : 'Run 100 analytics refreshes'}
          </button>

          {analyticsResult ? (
            <div className="result-box">
              <div className="result-metrics">
                <div>
                  <span>Succeeded</span>
                  <strong className="mono text-success">
                    {analyticsResult.success}/100
                  </strong>
                </div>
                <div>
                  <span>Failed</span>
                  <strong
                    className={cx(
                      'mono',
                      analyticsResult.failed > 0 && 'text-danger',
                    )}
                  >
                    {analyticsResult.failed}
                  </strong>
                </div>
                <div>
                  <span>Wall time</span>
                  <strong className="mono">
                    {formatElapsed(analyticsResult.wallMs)}
                  </strong>
                </div>
              </div>
              <div className="latency-grid">
                <div>
                  <span>p50</span>
                  <strong className="mono">{formatLatency(analyticsResult.p50)}</strong>
                </div>
                <div>
                  <span>p95</span>
                  <strong className="mono">{formatLatency(analyticsResult.p95)}</strong>
                </div>
                <div>
                  <span>p99</span>
                  <strong className="mono">{formatLatency(analyticsResult.p99)}</strong>
                </div>
                <div>
                  <span>max</span>
                  <strong className="mono">{formatLatency(analyticsResult.max)}</strong>
                </div>
              </div>
              {analyticsResult.success > 0 ? (
                <div className="hist-block">
                  <div className="hist" aria-hidden="true">
                    {analyticsResult.histogram.map((count, index) => (
                      <span
                        key={index}
                        className={cx('hist__bar', count === 0 && 'is-empty')}
                        style={{
                          height: `${count === 0 ? 4 : Math.max(10, (count / analyticsHistMax) * 100)}%`,
                        }}
                        title={`${count} requests`}
                      />
                    ))}
                  </div>
                  <div className="hist-labels mono">
                    <span>{formatLatency(analyticsResult.min)}</span>
                    <span>latency distribution</span>
                    <span>{formatLatency(analyticsResult.max)}</span>
                  </div>
                </div>
              ) : null}
              {analyticsResult.errorSample ? (
                <div className="field-error">
                  <TriangleAlert size={13} />
                  {analyticsResult.errorSample}
                </div>
              ) : null}
            </div>
          ) : !analyticsRunning ? (
            <div className="stress-placeholder">
              Run to measure wall time, p50/p95/p99 latency, and the distribution across
              100 concurrent reads.
            </div>
          ) : null}
        </article>

        {/* 3. Webhook burst */}
        <article className="card stress-card">
          <div className="stress-card__head">
            <span className="stress-card__icon stress-card__icon--amber">
              <Webhook size={18} />
            </span>
            <div>
              <h3>Webhook burst: slow vs healthy</h3>
              <p>
                Sends payout rows to both tenants at once. The slow tenant is switched to
                a 10s delay, which exceeds the 5s delivery timeout so its attempts retry
                and eventually fail; the healthy tenant answers 200 OK. Previous modes
                are restored when the run ends.
              </p>
            </div>
          </div>

          <div className="stress-form">
            <div className="form-row form-row--two">
              <label className="field">
                <span className="field__label">Slow tenant · 10s delay (times out)</span>
                <select
                  className="select"
                  value={slowTenant}
                  disabled={burstRunning}
                  onChange={(e) => {
                    const next = e.target.value as TenantId
                    if (next === healthyTenant) setHealthyTenant(slowTenant)
                    setSlowTenant(next)
                  }}
                >
                  {TENANTS.map((t) => (
                    <option value={t.id} key={t.id}>
                      {t.name}
                    </option>
                  ))}
                </select>
              </label>
              <label className="field">
                <span className="field__label">Healthy tenant · 200 OK</span>
                <select
                  className="select"
                  value={healthyTenant}
                  disabled={burstRunning}
                  onChange={(e) => {
                    const next = e.target.value as TenantId
                    if (next === slowTenant) setSlowTenant(healthyTenant)
                    setHealthyTenant(next)
                  }}
                >
                  {TENANTS.map((t) => (
                    <option value={t.id} key={t.id}>
                      {t.name}
                    </option>
                  ))}
                </select>
              </label>
            </div>
            <label className="field">
              <span className="field__label">Payouts per tenant</span>
              <select
                className="select"
                value={burstRows}
                disabled={burstRunning}
                onChange={(e) => setBurstRows(Number(e.target.value))}
              >
                {[5, 10, 20].map((rows) => (
                  <option value={rows} key={rows}>
                    {rows} payouts ({rows * 2} webhook events each)
                  </option>
                ))}
              </select>
            </label>
          </div>

          <div className="mode-summary">
            <span className="mode-summary__label">Current mock modes</span>
            <span>{TENANTS.map((t) => `${t.name} ${MOCK_MODE_LABELS[mockModes[t.id]]}`).join(' · ')}</span>
          </div>

          <div className="btn-row">
            <button
              type="button"
              className="btn btn--primary btn--grow"
              onClick={() => void runWebhookBurst()}
              disabled={burstRunning}
            >
              {burstRunning ? <Spinner size={14} /> : <Play size={14} />}
              {burstRunning ? 'Burst running…' : 'Run webhook burst'}
            </button>
            {burstRunning ? (
              <button
                type="button"
                className="btn btn--ghost"
                onClick={() => {
                  burstCancelRef.current = true
                }}
              >
                <Square size={13} />
                Stop
              </button>
            ) : null}
          </div>

          {burstRunning && burstStage ? (
            <div className="stress-progress">
              <Spinner size={12} />
              <span className="mono">{burstStage}</span>
            </div>
          ) : null}

          {burstWarning ? (
            <div className="inline-warn" role="status">
              <TriangleAlert size={13} />
              <span>{burstWarning}</span>
            </div>
          ) : null}

          {burstError ? (
            <div className="field-error" role="alert">
              <TriangleAlert size={13} />
              {burstError}
            </div>
          ) : null}

          {burstResult ? (
            <div className="burst-compare">
              <BurstColumn role="healthy" summary={burstResult.healthy} />
              <BurstColumn role="slow" summary={burstResult.slow} />
              <div className="burst-note">
                <FlaskConical size={13} />
                Healthy deliveries finish while the slow tenant keeps retrying; each
                payout emits 2 events (CREATED + SETTLED/FAILED).
              </div>
            </div>
          ) : !burstRunning ? (
            <div className="stress-placeholder">
              Run to compare delivered events and latency on the healthy tenant against
              pending/retrying events on the slow tenant in real time.
            </div>
          ) : null}
        </article>
      </div>

      <div className="stress-footnote">
        <span className="mono">
          {mockModes.foodfast ? `foodfast=${MOCK_MODE_LABELS[mockModes.foodfast]}` : ''}
          {' · '}
          {mockModes.shopkart ? `shopkart=${MOCK_MODE_LABELS[mockModes.shopkart]}` : ''}
        </span>
        <span className="dot-sep" />
        <span>
          Burst external refs are namespaced per run ({burstResult ? `latest ${burstResult.runId}` : 'none yet'}) and
          amounts are {formatNumber(100)} cents each.
        </span>
      </div>
    </section>
  )
}
