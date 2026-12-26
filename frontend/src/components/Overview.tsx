import type { ReactNode } from 'react'
import { Activity, RefreshCw, TriangleAlert, Trophy, Users } from 'lucide-react'
import {
  formatClock,
  formatMoney,
  formatNumber,
  formatPercent,
} from '../format'
import type { AnalyticsSummary, TenantId } from '../types'
import { tenantName } from '../types'
import { EmptyState, Spinner } from './ui'

interface OverviewProps {
  tenant: TenantId
  analytics: AnalyticsSummary | null
  loading: boolean
  refreshing: boolean
  error: string | null
  updatedAt: number | null
  onRefresh: () => void
}

function MetricCard({
  icon,
  label,
  value,
  sub,
  tone,
}: {
  icon: ReactNode
  label: string
  value: string
  sub: string
  tone: 'accent' | 'success' | 'warning' | 'danger' | 'neutral'
}) {
  return (
    <div className={`card metric-card metric-card--${tone}`}>
      <div className="metric-card__top">
        <span className="metric-card__icon">{icon}</span>
        <span className="metric-card__label">{label}</span>
      </div>
      <div className="metric-card__value mono">{value}</div>
      <div className="metric-card__sub">{sub}</div>
    </div>
  )
}

function OverviewSkeleton() {
  return (
    <div className="overview-grid" aria-hidden="true">
      <div className="metric-grid">
        {Array.from({ length: 3 }).map((_, i) => (
          <div className="card metric-card" key={i}>
            <span className="skeleton skeleton--line" style={{ width: '42%' }} />
            <span className="skeleton skeleton--hero" />
            <span className="skeleton skeleton--line" style={{ width: '58%' }} />
          </div>
        ))}
      </div>
      <div className="card recipients-card">
        <span className="skeleton skeleton--line" style={{ width: '38%' }} />
        <div className="skeleton-stack">
          {Array.from({ length: 4 }).map((_, i) => (
            <span className="skeleton skeleton--bar" key={i} />
          ))}
        </div>
      </div>
    </div>
  )
}

export function Overview({
  tenant,
  analytics,
  loading,
  refreshing,
  error,
  updatedAt,
  onRefresh,
}: OverviewProps) {
  const top = analytics?.top_recipients ?? []
  const maxTotal = top.reduce((max, r) => Math.max(max, r.total_cents), 0) || 1
  const failureRate = analytics?.failure_rate ?? 0
  const failureTone =
    failureRate > 0.05 ? 'danger' : failureRate > 0.005 ? 'warning' : 'success'

  return (
    <section id="overview" className="section">
      <header className="section-head">
        <div className="section-head__copy">
          <div className="eyebrow">
            <span className="eyebrow__line" />
            Live analytics
          </div>
          <h2>Last 24 hours at a glance</h2>
          <p>
            Settled volume, failure ratio and top recipients for{' '}
            <strong>{tenantName(tenant)}</strong>. Cached in Redis and auto-refreshed
            so dashboards stay fast under load; Refresh recomputes immediately.
          </p>
        </div>
        <div className="section-actions">
          {updatedAt ? (
            <span className="updated-at">Updated {formatClock(updatedAt)}</span>
          ) : null}
          <button
            type="button"
            className="btn btn--ghost"
            onClick={onRefresh}
            disabled={refreshing || (loading && !analytics)}
          >
            {refreshing ? <Spinner size={14} /> : <RefreshCw size={15} />}
            Refresh
          </button>
        </div>
      </header>

      {error && !analytics ? (
        <div className="alert alert--danger" role="alert">
          <TriangleAlert size={16} />
          <span>Couldn’t load analytics: {error}</span>
          <button type="button" className="btn btn--sm btn--ghost" onClick={onRefresh}>
            Retry
          </button>
        </div>
      ) : null}

      {loading && !analytics ? <OverviewSkeleton /> : null}

      {analytics ? (
        <div className="overview-grid">
          <div className="metric-grid">
            <MetricCard
              icon={<Activity size={17} />}
              label="24h settled volume"
              value={formatMoney(analytics.total_volume_cents)}
              sub="Settled payouts in the last 24h"
              tone="accent"
            />
            <MetricCard
              icon={<TriangleAlert size={17} />}
              label="Failure rate"
              value={formatPercent(analytics.failure_rate)}
              sub="Failed ÷ (settled + failed)"
              tone={failureTone}
            />
            <MetricCard
              icon={<Trophy size={17} />}
              label="Top recipient"
              value={top[0]?.recipient_account_id ?? '—'}
              sub={
                top[0]
                  ? `${formatMoney(top[0].total_cents)} settled`
                  : 'No settled payouts yet'
              }
              tone="neutral"
            />
          </div>

          <div className="card recipients-card">
            <div className="card-head card-head--tight">
              <div>
                <h3>Top recipients</h3>
                <p>Last 24h · by settled volume</p>
              </div>
              <span className="card-chip">
                <Users size={13} />
                {top.length} {top.length === 1 ? 'recipient' : 'recipients'}
              </span>
            </div>
            {top.length === 0 ? (
              <EmptyState
                icon={<Users size={20} />}
                title="No settled payouts yet"
                hint="Upload a payout CSV to populate recipient volume."
                compact
              />
            ) : (
              <div className="recipient-list">
                {top.map((recipient, index) => {
                  const pct = Math.max(4, (recipient.total_cents / maxTotal) * 100)
                  return (
                    <div className="recipient-row" key={recipient.recipient_account_id}>
                      <div className="recipient-row__top">
                        <span className="recipient-rank mono">
                          {String(index + 1).padStart(2, '0')}
                        </span>
                        <span className="recipient-name">{recipient.recipient_account_id}</span>
                        <span className="recipient-total mono">
                          {formatMoney(recipient.total_cents)}
                        </span>
                      </div>
                      <div className="recipient-bar" aria-hidden="true">
                        <div
                          className="recipient-bar__fill"
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                    </div>
                  )
                })}
              </div>
            )}
          </div>
        </div>
      ) : null}

      {error && analytics ? (
        <div className="inline-warn" role="status">
          <TriangleAlert size={14} />
          Auto-refresh failed: {error}. Showing the last successful snapshot.
        </div>
      ) : null}

      {analytics ? (
        <div className="overview-foot">
          <span>
            <strong>{formatNumber(top.length)}</strong> recipients in top-10 window
          </span>
          <span className="dot-sep" />
          <span>Redis cached · manual Refresh bypasses cache</span>
        </div>
      ) : null}
    </section>
  )
}
