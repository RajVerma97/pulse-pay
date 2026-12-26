import { useCallback, useEffect, useRef, useState } from 'react'
import {
  ChevronLeft,
  ChevronRight,
  Inbox,
  RefreshCw,
  TriangleAlert,
} from 'lucide-react'
import { listPayouts } from '../api'
import { formatMoney, formatNumber } from '../format'
import type { PayoutItem, TenantId } from '../types'
import { tenantName } from '../types'
import { Badge, EmptyState, payoutTone, SkeletonRows, Spinner } from './ui'

const PAGE_SIZES = [25, 50, 100]

export function PayoutsPanel({ tenant }: { tenant: TenantId }) {
  const [limit, setLimit] = useState(25)
  const [cursorStack, setCursorStack] = useState<number[]>([0])
  const [items, setItems] = useState<PayoutItem[]>([])
  const [hasMore, setHasMore] = useState(false)
  const [loading, setLoading] = useState(true)
  const [refreshing, setRefreshing] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const reqRef = useRef(0)

  const after = cursorStack[cursorStack.length - 1] ?? 0
  const pageNumber = cursorStack.length

  const load = useCallback(
    async (silent: boolean) => {
      const req = ++reqRef.current
      if (silent) setRefreshing(true)
      else setLoading(true)
      setError(null)
      try {
        // Fetch one extra row so Next is only enabled when another page exists.
        const data = await listPayouts(tenant, after, limit + 1)
        if (req !== reqRef.current) return
        setItems(data.slice(0, limit))
        setHasMore(data.length > limit)
      } catch (err: unknown) {
        if (req !== reqRef.current) return
        setError(err instanceof Error ? err.message : 'Could not load payouts')
      } finally {
        if (req === reqRef.current) {
          setLoading(false)
          setRefreshing(false)
        }
      }
    },
    [tenant, after, limit],
  )

  useEffect(() => {
    setItems([])
    setHasMore(false)
    void load(false)
  }, [load])

  // Keep the table live: new payouts appear after an upload without a manual
  // refresh. Cursor pages stay stable because keyset pagination is unchanged.
  useEffect(() => {
    const id = window.setInterval(() => {
      if (document.visibilityState === 'visible') void load(true)
    }, 3000)
    return () => window.clearInterval(id)
  }, [load])

  function handleLimitChange(nextLimit: number) {
    setLimit(nextLimit)
    setCursorStack([0])
  }

  function nextPage() {
    if (loading || !hasMore) return
    const last = items[items.length - 1]
    if (!last) return
    setCursorStack((stack) => [...stack, last.id])
  }

  function prevPage() {
    if (loading) return
    setCursorStack((stack) => (stack.length > 1 ? stack.slice(0, -1) : stack))
  }

  const showEmpty = !loading && !error && items.length === 0
  const tableDim = loading && items.length > 0
  const busy = loading || refreshing

  return (
    <section id="payouts" className="section">
      <header className="section-head">
        <div className="section-head__copy">
          <div className="eyebrow">
            <span className="eyebrow__line" />
            02 · Explorer
          </div>
          <h2>Payouts explorer</h2>
          <p>
            Keyset pagination on <code>id &gt; cursor</code> for{' '}
            <strong>{tenantName(tenant)}</strong> — pages stay stable while new batches
            are still being ingested.
          </p>
        </div>
        <div className="section-actions">
          <button
            type="button"
            className="btn btn--ghost"
            onClick={() => void load(false)}
            disabled={busy}
          >
            {busy ? <Spinner size={14} /> : <RefreshCw size={15} />}
            Refresh
          </button>
        </div>
      </header>

      <div className="card table-card">
        <div className="table-toolbar">
          <div className="table-toolbar__meta">
            <span className="mono chip-soft">after = {after}</span>
            <span className="mono chip-soft">limit = {limit}</span>
            {(loading || refreshing) && items.length > 0 ? (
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
            <span>Couldn’t load payouts: {error}</span>
            <button
              type="button"
              className="btn btn--sm btn--ghost"
              onClick={() => void load(false)}
            >
              Retry
            </button>
          </div>
        ) : null}

        {loading && items.length === 0 ? (
          <SkeletonRows rows={8} cols={5} />
        ) : showEmpty ? (
          <EmptyState
            icon={<Inbox size={22} />}
            title={
              pageNumber > 1
                ? 'No more payouts at this cursor'
                : `No payouts for ${tenantName(tenant)} yet`
            }
            hint={
              pageNumber > 1
                ? 'Head back to the previous page.'
                : 'Upload a CSV batch above; settled and failed payouts will appear here.'
            }
          />
        ) : items.length > 0 ? (
          <div className={`table-wrap ${tableDim ? 'is-dimmed' : ''}`}>
            <table className="data-table">
              <thead>
                <tr>
                  <th>ID</th>
                  <th>External ref</th>
                  <th>Recipient</th>
                  <th className="align-right">Amount</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {items.map((payout) => (
                  <tr key={payout.id}>
                    <td className="mono muted">#{payout.id}</td>
                    <td>
                      <span className="ref-text" title={payout.external_ref}>
                        {payout.external_ref}
                      </span>
                    </td>
                    <td>
                      <span className="recipient-pill">
                        <span className="recipient-pill__dot" />
                        {payout.recipient_account_id}
                      </span>
                    </td>
                    <td className="mono align-right amount-cell">
                      {formatMoney(payout.amount_cents)}
                    </td>
                    <td>
                      <Badge tone={payoutTone(payout.status)}>{payout.status}</Badge>
                      {payout.reason ? (
                        <div className="cell-sub">reason: {payout.reason}</div>
                      ) : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : null}

        <div className="table-pager">
          <span className="pager-info">
            Page <strong className="mono">{pageNumber}</strong>
            <span className="dot-sep" />
            Showing <strong className="mono">{formatNumber(items.length)}</strong> rows
            {items.length > 0 ? (
              <>
                <span className="dot-sep" />
                IDs <strong className="mono">{items[0].id}</strong>–
                <strong className="mono">{items[items.length - 1].id}</strong>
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
      </div>
    </section>
  )
}
