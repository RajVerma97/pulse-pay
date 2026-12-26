import { useCallback, useEffect, useRef, useState } from 'react'
import {
  Activity,
  FlaskConical,
  LayoutDashboard,
  Table2,
  Upload,
  Wallet,
  Webhook,
  WifiOff,
  Zap,
} from 'lucide-react'
import {
  getAnalytics,
  getHealth,
  getMockMode,
  getTotalBalance,
  setMockMode,
} from './api'
import { cx, formatClock, formatMoney } from './format'
import type { AnalyticsSummary, HealthResponse, MockMode, TenantId } from './types'
import {
  DEFAULT_TENANT,
  MOCK_MODE_LABELS,
  TENANTS,
  tenantName,
} from './types'
import { Overview } from './components/Overview'
import { PayoutsPanel } from './components/PayoutsPanel'
import { StressPanel } from './components/StressPanel'
import { Toasts, type ToastItem, type ToastTone } from './components/Toasts'
import { UploadPanel } from './components/UploadPanel'
import { WebhooksPanel } from './components/WebhooksPanel'

const NAV_ITEMS = [
  { id: 'overview', label: 'Overview', icon: LayoutDashboard },
  { id: 'ingestion', label: 'Batch ingestion', icon: Upload },
  { id: 'payouts', label: 'Payout explorer', icon: Table2 },
  { id: 'webhooks', label: 'Webhooks', icon: Webhook },
  { id: 'stress', label: 'Stress lab', icon: FlaskConical },
] as const

export default function App() {
  const [tenant, setTenant] = useState<TenantId>(DEFAULT_TENANT)
  const [activeSection, setActiveSection] = useState<string>('overview')

  // ----- Live total system balance -----
  const [balance, setBalance] = useState<number | null>(null)
  const [balanceOnline, setBalanceOnline] = useState(true)
  const [balanceUpdatedAt, setBalanceUpdatedAt] = useState<number | null>(null)

  const refreshBalance = useCallback(async () => {
    try {
      const res = await getTotalBalance()
      setBalance(res.total_balance_cents)
      setBalanceOnline(true)
      setBalanceUpdatedAt(Date.now())
    } catch {
      setBalanceOnline(false)
    }
  }, [])

  useEffect(() => {
    void refreshBalance()
    const id = window.setInterval(() => {
      void refreshBalance()
    }, 2000)
    return () => window.clearInterval(id)
  }, [refreshBalance])

  // ----- API + datastore readiness (raw /health) -----
  const [health, setHealth] = useState<HealthResponse | null>(null)
  const [healthChecked, setHealthChecked] = useState(false)

  const refreshHealth = useCallback(async () => {
    try {
      setHealth(await getHealth())
    } catch {
      setHealth(null)
    } finally {
      setHealthChecked(true)
    }
  }, [])

  useEffect(() => {
    void refreshHealth()
    const id = window.setInterval(() => {
      void refreshHealth()
    }, 5000)
    return () => window.clearInterval(id)
  }, [refreshHealth])

  // ----- Tenant analytics (cached server-side) -----
  const [analytics, setAnalytics] = useState<AnalyticsSummary | null>(null)
  const [analyticsLoading, setAnalyticsLoading] = useState(true)
  const [analyticsRefreshing, setAnalyticsRefreshing] = useState(false)
  const [analyticsError, setAnalyticsError] = useState<string | null>(null)
  const [analyticsUpdatedAt, setAnalyticsUpdatedAt] = useState<number | null>(null)
  const analyticsReq = useRef(0)

  const refreshAnalytics = useCallback(
    async (options?: { manual?: boolean }) => {
      const req = ++analyticsReq.current
      if (options?.manual) setAnalyticsRefreshing(true)
      try {
        const data = await getAnalytics(tenant, { refresh: options?.manual })
        if (req !== analyticsReq.current) return
        setAnalytics(data)
        setAnalyticsError(null)
        setAnalyticsUpdatedAt(Date.now())
      } catch (err: unknown) {
        if (req !== analyticsReq.current) return
        setAnalyticsError(
          err instanceof Error ? err.message : 'Could not load analytics',
        )
      } finally {
        if (options?.manual) setAnalyticsRefreshing(false)
        if (req === analyticsReq.current) setAnalyticsLoading(false)
      }
    },
    [tenant],
  )

  useEffect(() => {
    setAnalytics(null)
    setAnalyticsError(null)
    setAnalyticsLoading(true)
    setAnalyticsUpdatedAt(null)
    void refreshAnalytics()
    const id = window.setInterval(() => {
      if (document.visibilityState === 'visible') void refreshAnalytics()
    }, 10_000)
    return () => window.clearInterval(id)
  }, [refreshAnalytics])

  // ----- Toasts -----
  const [toasts, setToasts] = useState<ToastItem[]>([])
  const toastSeq = useRef(0)
  const pushToast = useCallback((message: string, tone: ToastTone = 'info') => {
    const id = ++toastSeq.current
    setToasts((prev) => [...prev.slice(-3), { id, message, tone }])
    window.setTimeout(() => {
      setToasts((prev) => prev.filter((t) => t.id !== id))
    }, 5000)
  }, [])

  const dismissToast = useCallback((id: number) => {
    setToasts((prev) => prev.filter((t) => t.id !== id))
  }, [])

  // ----- Mock webhook modes (per tenant) -----
  const [mockModes, setMockModes] = useState<Record<TenantId, MockMode>>({
    foodfast: 'ok',
    shopkart: 'ok',
  })
  const [modeSaving, setModeSaving] = useState<Partial<Record<TenantId, boolean>>>({})
  const modeSyncReq = useRef(0)

  const refreshMockModes = useCallback(async () => {
    const req = ++modeSyncReq.current
    const results = await Promise.allSettled(TENANTS.map((t) => getMockMode(t.id)))
    if (req !== modeSyncReq.current) return
    const next: Partial<Record<TenantId, MockMode>> = {}
    results.forEach((result, index) => {
      if (result.status === 'fulfilled') next[TENANTS[index].id] = result.value.mode
    })
    if (Object.keys(next).length === 0) return
    setMockModes((prev) => ({ ...prev, ...next }))
  }, [])

  useEffect(() => {
    void refreshMockModes()
    const id = window.setInterval(() => {
      if (document.visibilityState === 'visible') void refreshMockModes()
    }, 10_000)
    return () => window.clearInterval(id)
  }, [refreshMockModes])

  const updateMockMode = useCallback(
    async (
      target: TenantId,
      mode: MockMode,
      options?: { silent?: boolean },
    ): Promise<void> => {
      modeSyncReq.current++
      setModeSaving((prev) => ({ ...prev, [target]: true }))
      try {
        await setMockMode(target, mode)
        modeSyncReq.current++
        setMockModes((prev) => ({ ...prev, [target]: mode }))
        if (!options?.silent) {
          pushToast(
            `${tenantName(target)} mock receiver → ${MOCK_MODE_LABELS[mode]}`,
            'success',
          )
        }
      } catch (err: unknown) {
        if (!options?.silent) {
          pushToast(
            err instanceof Error ? err.message : 'Could not update mock mode',
            'error',
          )
        }
        throw err
      } finally {
        setModeSaving((prev) => {
          const next = { ...prev }
          delete next[target]
          return next
        })
      }
    },
    [pushToast],
  )

  const handleActivity = useCallback(() => {
    void refreshBalance()
    void refreshAnalytics()
  }, [refreshBalance, refreshAnalytics])

  // ----- Scroll spy for sidebar navigation -----
  useEffect(() => {
    const observer = new IntersectionObserver(
      (entries) => {
        const visible = entries
          .filter((entry) => entry.isIntersecting)
          .sort((a, b) => b.intersectionRatio - a.intersectionRatio)[0]
        if (visible?.target.id) setActiveSection(visible.target.id)
      },
      { rootMargin: '-15% 0px -60% 0px', threshold: [0.05, 0.25, 0.5] },
    )
    for (const item of NAV_ITEMS) {
      const el = document.getElementById(item.id)
      if (el) observer.observe(el)
    }
    return () => observer.disconnect()
  }, [])

  const healthOk = health?.status === 'ok'
  const healthTitle = !healthChecked
    ? 'Checking API…'
    : health === null
      ? 'API unreachable'
      : healthOk
        ? 'API connected'
        : 'API degraded'
  const healthDot = !healthChecked
    ? 'status-dot--idle'
    : healthOk
      ? 'status-dot--ok'
      : 'status-dot--bad'
  const serviceDot = (value: HealthResponse['postgres'] | undefined) =>
    value === 'ok'
      ? 'status-dot--ok'
      : value === 'down'
        ? 'status-dot--bad'
        : 'status-dot--idle'
  const serviceText = (value: HealthResponse['postgres'] | undefined) =>
    value === 'ok' ? 'text-success' : value === 'down' ? 'text-danger' : 'muted'

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <a className="brand" href="#overview" aria-label="PulsePay home">
          <span className="brand__mark">
            <Zap size={18} />
          </span>
          <span className="brand__text">
            <strong>PulsePay</strong>
            <span>Operations console</span>
          </span>
        </a>

        <nav className="nav" aria-label="Dashboard sections">
          <span className="nav__label">Workspace</span>
          {NAV_ITEMS.map((item) => {
            const Icon = item.icon
            const active = activeSection === item.id
            return (
              <a
                key={item.id}
                href={`#${item.id}`}
                className={cx('nav__item', active && 'is-active')}
                onClick={() => setActiveSection(item.id)}
                aria-current={active ? 'true' : undefined}
              >
                <Icon size={16} />
                <span>{item.label}</span>
              </a>
            )
          })}
        </nav>

        <div className="sidebar__spacer" />

        <div
          className="status-card"
          title={health ? `Health status: ${health.status}` : undefined}
        >
          <div className="status-card__row">
            <span className={cx('status-dot', healthDot)} />
            <span className="status-card__title">{healthTitle}</span>
          </div>
          <div className="status-card__services">
            <span className="status-card__service">
              <span className={cx('status-dot', serviceDot(health?.postgres))} />
              Postgres
              <strong className={serviceText(health?.postgres)}>
                {health?.postgres ?? '—'}
              </strong>
            </span>
            <span className="status-card__service">
              <span className={cx('status-dot', serviceDot(health?.redis))} />
              Redis
              <strong className={serviceText(health?.redis)}>
                {health?.redis ?? '—'}
              </strong>
            </span>
          </div>
          <div className="status-card__meta">
            <span className="mono">/api → api:8080</span>
            <span>Health polled every 5s</span>
          </div>
        </div>

        <div className="sidebar__foot">
          <span>Bulk payouts & webhooks</span>
          <span className="muted">Senior take-home build</span>
        </div>
      </aside>

      <div className="main">
        <header className="topbar">
          <div className="topbar__tenant">
            <span className="topbar__label">Active tenant</span>
            <div
              className="segmented tenant-segmented"
              role="group"
              aria-label="Active tenant"
            >
              {TENANTS.map((t) => (
                <button
                  type="button"
                  key={t.id}
                  className={cx('segmented__btn', tenant === t.id && 'is-active')}
                  aria-pressed={tenant === t.id}
                  onClick={() => setTenant(t.id)}
                >
                  <span className={`tenant-dot tenant-dot--${t.id}`} />
                  {t.name}
                </button>
              ))}
            </div>
          </div>

          <div
            className={cx('balance-pill', !balanceOnline && 'is-offline')}
            title={
              balanceUpdatedAt
                ? `Last updated ${formatClock(balanceUpdatedAt)}`
                : 'Waiting for the first balance sample'
            }
          >
            <span className="balance-pill__icon">
              <Wallet size={17} />
            </span>
            <div className="balance-pill__copy">
              <span className="balance-pill__label">Total system balance</span>
              <span className="balance-pill__value mono">
                {balance === null ? '—' : formatMoney(balance)}
              </span>
            </div>
            <div className="balance-pill__live">
              {balanceOnline ? (
                <span className="live-dot" />
              ) : (
                <WifiOff size={13} />
              )}
              <span>
                {balanceOnline
                  ? balanceUpdatedAt
                    ? `Live · ${formatClock(balanceUpdatedAt)}`
                    : 'Live · syncing'
                  : 'Reconnecting'}
              </span>
            </div>
          </div>
        </header>

        <main className="content">
          <div className="page-head">
            <div>
              <div className="page-head__eyebrow">
                PulsePay · {tenantName(tenant)}
              </div>
              <h1>Operations dashboard</h1>
              <p>
                Monitor ingestion, settlement, webhook delivery and system invariants in
                real time.
              </p>
            </div>
            <div className="page-head__meta">
              <span className="meta-pill">
                <Activity size={13} />
                Analytics refresh · 10s
              </span>
              <span className="meta-pill">
                <span
                  className={cx(
                    'status-dot',
                    balanceOnline ? 'status-dot--ok' : 'status-dot--bad',
                  )}
                />
                Balance poll · 2s
              </span>
            </div>
          </div>

          <Overview
            tenant={tenant}
            analytics={analytics}
            loading={analyticsLoading}
            refreshing={analyticsRefreshing}
            error={analyticsError}
            updatedAt={analyticsUpdatedAt}
            onRefresh={() => void refreshAnalytics({ manual: true })}
          />

          <UploadPanel
            key={`upload-${tenant}`}
            tenant={tenant}
            pushToast={pushToast}
          />

          <PayoutsPanel key={`payouts-${tenant}`} tenant={tenant} />

          <WebhooksPanel
            key={`webhooks-${tenant}`}
            tenant={tenant}
            mockModes={mockModes}
            modeSaving={modeSaving}
            onModeChange={updateMockMode}
            pushToast={pushToast}
          />

          <StressPanel
            tenant={tenant}
            mockModes={mockModes}
            updateMockMode={updateMockMode}
            onActivity={handleActivity}
            pushToast={pushToast}
          />

          <footer className="content-foot">
            <span>PulsePay · Multi-tenant bulk payout &amp; webhook platform</span>
            <span className="dot-sep" />
            <span>Single-origin proxy · /api → api:8080</span>
          </footer>
        </main>
      </div>

      <Toasts toasts={toasts} onDismiss={dismissToast} />
    </div>
  )
}
