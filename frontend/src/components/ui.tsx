import type { ReactNode } from 'react'
import { cx } from '../format'
import type { BatchStatus, DeliveryStatus } from '../types'

export type BadgeTone = 'success' | 'danger' | 'warning' | 'accent' | 'neutral'

export function Badge({
  tone,
  children,
  pulse,
}: {
  tone: BadgeTone
  children: ReactNode
  pulse?: boolean
}) {
  return (
    <span className={cx('badge', `badge--${tone}`, pulse && 'badge--pulse')}>{children}</span>
  )
}

export function payoutTone(status: string): BadgeTone {
  switch (status) {
    case 'SETTLED':
      return 'success'
    case 'FAILED':
      return 'danger'
    case 'CREATED':
      return 'warning'
    default:
      return 'neutral'
  }
}

export function batchTone(status: BatchStatus): BadgeTone {
  switch (status) {
    case 'COMPLETED':
      return 'success'
    case 'FAILED':
      return 'danger'
    case 'INGESTING':
      return 'accent'
    default:
      return 'neutral'
  }
}

export function deliveryTone(status: DeliveryStatus): BadgeTone {
  switch (status) {
    case 'DELIVERED':
      return 'success'
    case 'FAILED':
      return 'danger'
    default:
      return 'warning'
  }
}

export function Spinner({ size = 14 }: { size?: number }) {
  return (
    <span
      className="spinner"
      style={{ width: size, height: size }}
      role="img"
      aria-label="Loading"
    />
  )
}

export function SectionHeader({
  eyebrow,
  title,
  description,
  actions,
}: {
  eyebrow: string
  title: string
  description: string
  actions?: ReactNode
}) {
  return (
    <header className="section-head">
      <div className="section-head__copy">
        <div className="eyebrow">
          <span className="eyebrow__line" />
          {eyebrow}
        </div>
        <h2>{title}</h2>
        <p>{description}</p>
      </div>
      {actions ? <div className="section-actions">{actions}</div> : null}
    </header>
  )
}

export function EmptyState({
  icon,
  title,
  hint,
  compact,
}: {
  icon: ReactNode
  title: string
  hint?: string
  compact?: boolean
}) {
  return (
    <div className={cx('empty', compact && 'empty--compact')}>
      <div className="empty__icon">{icon}</div>
      <div className="empty__title">{title}</div>
      {hint ? <div className="empty__hint">{hint}</div> : null}
    </div>
  )
}

export function SkeletonRows({ rows = 6, cols = 5 }: { rows?: number; cols?: number }) {
  return (
    <div className="skeleton-table" aria-hidden="true">
      {Array.from({ length: rows }).map((_, r) => (
        <div className="skeleton-table__row" key={r}>
          {Array.from({ length: cols }).map((__, c) => (
            <span
              className="skeleton"
              key={c}
              style={{ width: `${40 + ((r * 17 + c * 29) % 45)}%` }}
            />
          ))}
        </div>
      ))}
    </div>
  )
}

export function HelperNote({ children }: { children: ReactNode }) {
  return <p className="hint">{children}</p>
}
