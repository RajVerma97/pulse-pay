import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import {
  ChevronLeft,
  ChevronRight,
  Inbox,
  RefreshCw,
  RotateCcw,
  TriangleAlert,
  Webhook,
} from 'lucide-react'
import { listWebhookEvents, replayWebhookEvent } from '../api'
import {
  cx,
  formatClock,
  formatLatency,
  formatNumber,
} from '../format'
import type {
  DeliveryStatus,
  MockMode,
  TenantId,
  WebhookEvent,
} from '../types'
import { MOCK_MODE_LABELS, TENANTS, tenantName } from '../types'
import type { ToastTone } from './Toasts'
import {
  Badge,
  deliveryTone,
  EmptyState,
  payoutTone,
  SectionHeader,
  SkeletonRows,
  Spinner,
} from './ui'

const MODE_OPTIONS: Array<{ mode: MockMode; label: string }> = [
  { mode: 'ok', label: '200 OK' },
  { mode: 'error', label: '500 Error' },
  { mode: 'delay', label: '10s Delay' },
]

type FilterStatus = 'ALL' | DeliveryStatus

const FILTERS: Array<{ value: FilterStatus; label: string }> = [
  { value: 'ALL', label: 'All' },
  { value: 'PENDING', label: 'Pending' },
  { value: 'DELIVERED', label: 'Delivered' },
  { value: 'FAILED', label: 'Failed' },
]

const PAGE_SIZES = [25, 50, 100]
const DEFAULT_PAGE_SIZE = 25

interface WebhooksPanelProps {
  tenant: TenantId
  mockModes: Record<TenantId, MockMode>
  modeSaving: Partial<Record<TenantId, boolean>>
  onModeChange: (tenant: TenantId, mode: MockMode) => Promise<void>
  pushToast: (message: string, tone?: ToastTone) => void
}

export function WebhooksPanel({
  tenant,
  mockModes,
  modeSaving,
  onModeChange,
  pushToast,
}: WebhooksPanelProps) {
  const [pageEvents, setPageEvents] = useState<WebhookEvent[]>([])
  const [hasMore, setHasMore] = useState(false)
  const [latestEvents, setLatestEvents] = useState<WebhookEvent[]>([])
  const [filteredLatest, setFilteredLatest] = useState<{ filter: FilterStatus; count: number }>({
    filter: 'ALL',
    count: 0,
  })
  const [limit, setLimit] = useState(DEFAULT_PAGE_SIZE)
  const [cursorStack, setCursorStack] = useState<number[]>([0])
  const [loading, setLoading] = useState(true)
  const [syncing, setSyncing] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [updatedAt, setUpdatedAt] = useState<number | null>(null)
  const [filter, setFilter] = useState<FilterStatus>('ALL')
  const [autoRefresh, setAutoRefresh] = useState(true)
  const [replaying, setReplaying] = useState<Set<number>>(() => new Set())
  const reqRef = useRef(0)

  const after = cursorStack[cursorStack.length - 1] ?? 0
  const pageNumber = cursorStack.length

  const load = useCallback(
    async (showSpinner: boolean) => {
      const req = ++reqRef.current
      if (showSpinner) setLoading(true)
      else setSyncing(true)
      try {
        // Page events are filtered and paged server-side with a keyset cursor
        // (newest first, id < after). The latest 100 are also fetched so the
        // status tabs can show recent counts regardless of the current page.
        // The page request asks for one extra row to detect a next page.
        const latestPromise = listWebhookEvents(tenant, { limit: 100 })
        const filteredLatestPromise =
          filter === 'ALL'
            ? latestPromise
            : listWebhookEvents(tenant, { status: filter, limit: 100 })
        const pagePromise = listWebhookEvents(tenant, {
          status: filter === 'ALL' ? '' : filter,
          after,
          limit: limit + 1,
        })
        const [latest, latestForFilter, pageData] = await Promise.all([
          latestPromise,
          filteredLatestPromise,
          pagePromise,
        ])
        if (req !== reqRef.current) return
        setLatestEvents(latest)
        setFilteredLatest({ filter, count: latestForFilter.length })
        setPageEvents(pageData.slice(0, limit))
        setHasMore(pageData.length > limit)
        setError(null)
        setUpdatedAt(Date.now())
      } catch (err: unknown) {
        if (req !== reqRef.current) return
        setError(err instanceof Error ? err.message : 'Could not load webhook events')
      } finally {
        if (req === reqRef.current) {
          setLoading(false)
          setSyncing(false)
        }
      }
    },
    [tenant, filter, after, limit],
  )

  useEffect(() => {
    setLoading(true)
    setPageEvents([])
    setHasMore(false)
    void load(true)
  }, [load])

  useEffect(() => {
    if (!autoRefresh) return
    const id = window.setInterval(() => {
      if (document.visibilityState === 'visible') void load(false)
    }, 2000)
    return () => window.clearInterval(id)
  }, [autoRefresh, load])

  const counts = useMemo(() => {
    const base: Record<FilterStatus, number> = {
      ALL: latestEvents.length,
      PENDING: 0,
      DELIVERED: 0,
      FAILED: 0,
    }
    for (const event of latestEvents) base[event.status]++
    if (filter !== 'ALL') {
      base[filter] = Math.max(base[filter], filteredLatest.filter === filter ? filteredLatest.count : 0)
    }
    return base
  }, [latestEvents, filteredLatest, filter])

  const latestByPayout = useMemo(() => {
    const map = new Map<number, number>()
    for (const event of [...latestEvents, ...pageEvents]) {
      const payoutId = event.payload?.payout_id
      if (typeof payoutId !== 'number') continue
      map.set(payoutId, Math.max(map.get(payoutId) ?? 0, event.id))
    }
    return map
  }, [latestEvents, pageEvents])

  const visible = pageEvents

  function handleFilterChange(next: FilterStatus) {
    if (next === filter) return
    setFilter(next)
    setCursorStack([0])
  }

  function handleLimitChange(nextLimit: number) {
    setLimit(nextLimit)
    setCursorStack([0])
  }

  function nextPage() {
    if (loading || !hasMore) return
    const last = pageEvents[pageEvents.length - 1]
    if (!last) return
    setCursorStack((stack) => [...stack, last.id])
  }

  function prevPage() {
    if (loading) return
    setCursorStack((stack) => (stack.length > 1 ? stack.slice(0, -1) : stack))
  }

  async function handleReplay(event: WebhookEvent) {
    setReplaying((prev) => new Set(prev).add(event.id))
    try {
      await replayWebhookEvent(tenant, event.id)
      pushToast(`Event #${event.id} queued for replay`, 'success')
      await load(false)
    } catch (err: unknown) {
      pushToast(
        err instanceof Error ? err.message : `Could not replay event #${event.id}`,
        'error',
      )
    } finally {
      setReplaying((prev) => {
        const next = new Set(prev)
        next.delete(event.id)
        return next
      })
    }
  }

  return (
    <section id="webhooks" className="section">
      <SectionHeader
        eyebrow="03 · Delivery"
        title="Webhooks & mock endpoints"
        description="Every payout state change emits a signed webhook. Switch the built-in mock receiver between 200 OK, 500 Error, and a 10s delay per tenant, then inspect deliveries and replay permanently failed events."
      />

      <div className="card mode-card">
        <div className="card-head">
          <div>
            <h3>
              <Webhook size={16} />
              Mock receiver modes
            </h3>
            <p>
              Each tenant's registered endpoint points at{' '}
              <code>/mock-webhook/&lt;tenant&gt;</code>. Modes are independent, so one slow
              tenant never delays a healthy one.
            </p>
          </div>
          <Badge tone="neutral">in-memory state</Badge>
        </div>

        <div className="mode-grid">
          {TENANTS.map((t) => {
            const saving = Boolean(modeSaving[t.id])
            return (
              <div className="mode-row" key={t.id}>
                <div className="mode-tenant">
                  <span className={`tenant-mark tenant-mark--${t.id}`}>
                    {t.name.slice(0, 1)}
                  </span>
                  <div>
                    <div className="mode-tenant__name">
                      {t.name}
                      {saving ? (
                        <span className="mode-saving">
                          <Spinner size={11} /> updating
                        </span>
                      ) : null}
                    </div>
                    <div className="mode-tenant__id mono">/mock-webhook/{t.id}</div>
                  </div>
                </div>
                <div
                  className="segmented mode-segmented"
                  role="group"
                  aria-label={`${t.name} mock receiver mode`}
                >
                  {MODE_OPTIONS.map((option) => {
                    const active = mockModes[t.id] === option.mode
                    return (
                      <button
                        type="button"
                        key={option.mode}
                        className={cx(
                          'segmented__btn',
                          `mode-btn--${option.mode}`,
                          active && 'is-active',
                        )}
                        disabled={saving}
                        aria-pressed={active}
                        onClick={() => {
                          if (!active) void onModeChange(t.id, option.mode).catch(() => {})
                        }}
                      >
                        <span className={`mode-dot mode-dot--${option.mode}`} />
                        {option.label}
                      </button>
                    )
                  })}
                </div>
              </div>
            )
          })}
        </div>
        <p className="hint card-hint">
          Current selection: {TENANTS.map((t) => `${t.name} = ${MOCK_MODE_LABELS[mockModes[t.id]]}`).join(' · ')}.
          Mode state lives in API memory, resets if the API restarts, and is resynced
          every 10s.
        </p>
      </div>

      <div className="card events-card">
        <div className="card-head card-head--wrap">
          <div>
            <h3>Webhook deliveries</h3>
            <p>
              Newest-first events for <strong>{tenantName(tenant)}</strong>, filtered
              server-side by status and paged with keyset cursors. Each payout produces
              a <code>CREATED</code> event followed by <code>SETTLED</code> or{' '}
              <code>FAILED</code>; only the latest event per payout can be replayed.
            </p>
          </div>
          <div className="card-actions">
            <span className="updated-at">
              {syncing
                ? 'Syncing…'
                : updatedAt
                  ? `Updated ${formatClock(updatedAt)}`
                  : 'Not synced yet'}
            </span>
            <label className="switch">
              <input
                type="checkbox"
                checked={autoRefresh}
                onChange={(e) => setAutoRefresh(e.target.checked)}
              />
              <span className="switch__track">
                <span className="switch__thumb" />
              </span>
              <span className="switch__label">Live</span>
            </label>
            <button
              type="button"
              className="btn btn--ghost btn--icon"
              onClick={() => void load(pageEvents.length === 0)}
              disabled={loading || syncing}
              aria-label="Refresh webhook events"
              title="Refresh webhook events"
            >
              {loading || syncing ? (
                <Spinner size={14} />
              ) : (
                <RefreshCw size={15} />
              )}
            </button>
          </div>
        </div>

        <div className="tabs" role="group" aria-label="Filter webhook events by delivery status">
          {FILTERS.map((item) => (
            <button
              type="button"
              key={item.value}
              className={cx('tab', filter === item.value && 'is-active')}
              aria-pressed={filter === item.value}
              onClick={() => handleFilterChange(item.value)}
            >
              {item.label}
              <span className="tab__count mono">{counts[item.value]}</span>
            </button>
          ))}
        </div>

        <div className="table-toolbar">
          <div className="table-toolbar__meta">
            <span className="mono chip-soft">after = {after}</span>
            <span className="mono chip-soft">limit = {limit}</span>
            {(loading || syncing) && pageEvents.length > 0 ? (
              <span className="sync-note">
                <Spinner size={12} /> Syncing page…
              </span>
            ) : null}
          </div>
          <label className="field field--inline">
            <span className="field__label">Rows per page</span>
            <select
              className="select select--sm"
              value={limit}
              onChange={(e) => handleLimitChange(Number(e.target.value))}
              aria-label="Rows per page"
            >
              {PAGE_SIZES.map((size) => (
                <option value={size} key={size}>
                  {size}
                </option>
              ))}
            </select>
          </label>
        </div>

        {error ? (
          <div className="alert alert--danger alert--inset" role="alert">
            <TriangleAlert size={16} />
            <span>Couldn’t load webhook events: {error}</span>
            <button
              type="button"
              className="btn btn--sm btn--ghost"
              onClick={() => void load(false)}
            >
              Retry
            </button>
          </div>
        ) : null}

        {loading && visible.length === 0 ? (
          <SkeletonRows rows={6} cols={6} />
        ) : visible.length === 0 ? (
          <EmptyState
            icon={<Inbox size={22} />}
            title={
              pageNumber > 1
                ? 'No more webhook events at this cursor'
                : filter === 'ALL'
                  ? 'No webhook events yet'
                  : `No ${filter.toLowerCase()} events`
            }
            hint={
              pageNumber > 1
                ? 'Head back to the previous page.'
                : filter === 'ALL'
                  ? 'Upload a payout batch or run a stress test; deliveries will show up here.'
                  : 'Server returned no events with this delivery status.'
            }
          />
        ) : (
          <div className="table-wrap table-scroll">
            <table className="data-table events-table">
              <thead>
                <tr>
                  <th>Event</th>
                  <th>Reference</th>
                  <th>Delivery</th>
                  <th className="align-right">Attempts</th>
                  <th className="align-right">Latency</th>
                  <th>Last error</th>
                  <th className="align-right">Action</th>
                </tr>
              </thead>
              <tbody>
                {visible.map((event) => {
                  const payload = event.payload ?? {}
                  const eventType = payload.status ?? 'EVENT'
                  const reason =
                    typeof payload.reason === 'string' ? payload.reason : ''
                  const payoutId =
                    typeof payload.payout_id === 'number' ? payload.payout_id : null
                  const isReplaying = replaying.has(event.id)
                  const isSuperseded =
                    event.status === 'FAILED' &&
                    payoutId !== null &&
                    event.id < (latestByPayout.get(payoutId) ?? 0)
                  return (
                    <tr key={event.id}>
                      <td>
                        <div className="event-id">
                          <span className="mono">#{event.id}</span>
                          <Badge tone={payoutTone(eventType)}>{eventType}</Badge>
                        </div>
                      </td>
                      <td>
                        <div className="ref-text" title={payload.external_ref}>
                          {payload.external_ref ?? '—'}
                        </div>
                        <div className="cell-sub mono">
                          payout #{payload.payout_id ?? '—'}
                        </div>
                      </td>
                      <td>
                        <Badge
                          tone={deliveryTone(event.status)}
                          pulse={event.status === 'PENDING'}
                        >
                          {event.status}
                        </Badge>
                      </td>
                      <td className="mono align-right">{event.attempts}</td>
                      <td className="mono align-right">
                        {formatLatency(event.latency_ms)}
                      </td>
                      <td>
                        {event.last_error ? (
                          <span
                            className="error-text mono"
                            title={event.last_error}
                          >
                            {event.last_error}
                          </span>
                        ) : (
                          <span className="muted">—</span>
                        )}
                        {reason ? (
                          <div className="cell-sub">reason: {reason}</div>
                        ) : null}
                      </td>
                      <td className="align-right">
                        {event.status === 'FAILED' ? (
                          isSuperseded ? (
                            <span
                              title="A newer event exists for this payout; replay the latest event instead"
                            >
                              <Badge tone="neutral">Superseded</Badge>
                            </span>
                          ) : (
                            <button
                              type="button"
                              className="btn btn--secondary btn--sm"
                              onClick={() => void handleReplay(event)}
                              disabled={isReplaying}
                              title="Replay failed event"
                            >
                              {isReplaying ? (
                                <Spinner size={12} />
                              ) : (
                                <RotateCcw size={13} />
                              )}
                              Replay
                            </button>
                          )
                        ) : (
                          <span className="muted">—</span>
                        )}
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}

        <div className="table-pager">
          <span className="pager-info">
            Page <strong className="mono">{pageNumber}</strong>
            <span className="dot-sep" />
            Showing <strong className="mono">{formatNumber(visible.length)}</strong> events
            {visible.length > 0 ? (
              <>
                <span className="dot-sep" />
                IDs <strong className="mono">{visible[0].id}</strong>–
                <strong className="mono">{visible[visible.length - 1].id}</strong>
              </>
            ) : null}
          </span>
          <div className="pager-buttons">
            <button
              type="button"
              className="btn btn--secondary btn--sm"
              onClick={prevPage}
              disabled={loading || pageNumber <= 1}
            >
              <ChevronLeft size={15} />
              Previous
            </button>
            <button
              type="button"
              className="btn btn--secondary btn--sm"
              onClick={nextPage}
              disabled={loading || !hasMore}
              title={hasMore ? undefined : 'No further rows from this cursor'}
            >
              Next
              <ChevronRight size={15} />
            </button>
          </div>
        </div>

        <div className="table-foot">
          <span>
            {filter === 'ALL' ? 'All statuses' : `Server-filtered · ${filter}`}
          </span>
          <span className="dot-sep" />
          <span>Newest first · keyset cursor</span>
          <span className="dot-sep" />
          <span>Tab counts reflect latest 100 events</span>
          <span className="dot-sep" />
          <span>Auto-refresh every 2s when tab is visible</span>
        </div>
      </div>
    </section>
  )
}
