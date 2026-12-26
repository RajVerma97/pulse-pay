export type TenantId = 'foodfast' | 'shopkart'

export interface TenantInfo {
  id: TenantId
  name: string
  blurb: string
}

export const TENANTS: TenantInfo[] = [
  { id: 'foodfast', name: 'FoodFast', blurb: 'Food delivery · seeded tenant' },
  { id: 'shopkart', name: 'ShopKart', blurb: 'E-commerce · seeded tenant' },
]

export const DEFAULT_TENANT: TenantId = 'foodfast'

export function tenantName(id: TenantId): string {
  return TENANTS.find((t) => t.id === id)?.name ?? id
}

export type MockMode = 'ok' | 'error' | 'delay'

export const MOCK_MODE_LABELS: Record<MockMode, string> = {
  ok: '200 OK',
  error: '500 Error',
  delay: '10s Delay',
}

export type BatchStatus = 'PENDING' | 'INGESTING' | 'COMPLETED' | 'FAILED'

export interface BatchProgress {
  id: number
  status: BatchStatus
  rows_processed: number
  error_count: number
}

export type PayoutStatus = 'CREATED' | 'SETTLED' | 'FAILED'

export interface PayoutItem {
  id: number
  external_ref: string
  recipient_account_id: string
  amount_cents: number
  status: PayoutStatus
  reason: string
  settled_at: string | null
}

export interface AnalyticsRecipient {
  recipient_account_id: string
  total_cents: number
}

export interface AnalyticsSummary {
  total_volume_cents: number
  failure_rate: number
  top_recipients: AnalyticsRecipient[]
}

export type DeliveryStatus = 'PENDING' | 'DELIVERED' | 'FAILED'

export interface WebhookPayload {
  payout_id?: number
  external_ref?: string
  status?: string
  reason?: string
  [key: string]: unknown
}

export interface WebhookEvent {
  id: number
  payload: WebhookPayload
  status: DeliveryStatus
  attempts: number
  last_error: string
  latency_ms: number | null
  superseded: boolean
}

export interface BalanceResponse {
  total_balance_cents: number
}

export interface HealthResponse {
  status: 'ok' | 'unavailable'
  postgres: 'ok' | 'down'
  redis: 'ok' | 'down'
}

export interface UploadResponse {
  id: number
}

export interface TransferResponse {
  id: number
}
