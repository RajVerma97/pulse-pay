import type {
  AnalyticsSummary,
  BalanceResponse,
  BatchProgress,
  DeliveryStatus,
  HealthResponse,
  MockMode,
  PayoutItem,
  TenantId,
  TransferResponse,
  UploadResponse,
  WebhookEvent,
} from './types'

const API_BASE = '/api'

interface ApiEnvelope<T> {
  success: boolean
  data?: T
  error?: { code?: string; message?: string }
}

export class ApiError extends Error {
  status: number
  code?: string

  constructor(message: string, status = 0, code?: string) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let res: Response
  try {
    res = await fetch(`${API_BASE}${path}`, init)
  } catch {
    throw new ApiError('Network error — is the API reachable?', 0, 'NETWORK')
  }

  const text = await res.text()
  let body: ApiEnvelope<T> | null = null
  if (text) {
    try {
      body = JSON.parse(text) as ApiEnvelope<T>
    } catch {
      body = null
    }
  }

  if (!res.ok || !body?.success) {
    const message = body?.error?.message || `Request failed with status ${res.status}`
    throw new ApiError(message, res.status, body?.error?.code)
  }
  return body.data as T
}

export function getTotalBalance(): Promise<BalanceResponse> {
  return request<BalanceResponse>('/balance/total', { cache: 'no-store' })
}

// /health returns raw JSON (not the standard envelope) and uses 503 when
// Postgres or Redis is down, so parse it without the envelope helper.
export async function getHealth(): Promise<HealthResponse> {
  let res: Response
  try {
    res = await fetch(`${API_BASE}/health`, { cache: 'no-store' })
  } catch {
    throw new ApiError('Network error — is the API reachable?', 0, 'NETWORK')
  }

  let body: unknown
  try {
    body = await res.json()
  } catch {
    throw new ApiError(`Health check failed with status ${res.status}`, res.status, 'HEALTH')
  }
  if (
    typeof body !== 'object' ||
    body === null ||
    typeof (body as Partial<HealthResponse>).status !== 'string' ||
    typeof (body as Partial<HealthResponse>).postgres !== 'string' ||
    typeof (body as Partial<HealthResponse>).redis !== 'string'
  ) {
    throw new ApiError(`Health check failed with status ${res.status}`, res.status, 'HEALTH')
  }
  return body as HealthResponse
}

export function getAnalytics(
  tenant: TenantId,
  options: { refresh?: boolean } = {},
): Promise<AnalyticsSummary> {
  const query = options.refresh ? '?refresh=1' : ''
  return request<AnalyticsSummary>(`/tenants/${tenant}/analytics${query}`, { cache: 'no-store' })
}

export function listPayouts(tenant: TenantId, after: number, limit: number): Promise<PayoutItem[]> {
  const params = new URLSearchParams({ after: String(after), limit: String(limit) })
  return request<PayoutItem[]>(`/tenants/${tenant}/payouts?${params.toString()}`, { cache: 'no-store' })
}

export function uploadBatch(tenant: TenantId, file: File, idempotencyKey: string): Promise<UploadResponse> {
  const form = new FormData()
  form.append('file', file)
  return request<UploadResponse>(`/tenants/${tenant}/payout-batches`, {
    method: 'POST',
    headers: { 'Idempotency-Key': idempotencyKey },
    body: form,
  })
}

export function getBatchProgress(tenant: TenantId, batchId: number): Promise<BatchProgress> {
  return request<BatchProgress>(`/tenants/${tenant}/payout-batches/${batchId}`, { cache: 'no-store' })
}

export function errorReportUrl(tenant: TenantId, batchId: number): string {
  return `${API_BASE}/tenants/${tenant}/payout-batches/${batchId}/errors`
}

export function listWebhookEvents(
  tenant: TenantId,
  options: { status?: DeliveryStatus | ''; after?: number; limit?: number } = {},
): Promise<WebhookEvent[]> {
  const params = new URLSearchParams()
  if (options.status) params.set('status', options.status)
  if (options.after) params.set('after', String(options.after))
  if (options.limit) params.set('limit', String(options.limit))
  const query = params.toString()
  return request<WebhookEvent[]>(`/tenants/${tenant}/webhook-events${query ? `?${query}` : ''}`, {
    cache: 'no-store',
  })
}

export function replayWebhookEvent(tenant: TenantId, eventId: number): Promise<{ id: number }> {
  return request<{ id: number }>(`/tenants/${tenant}/webhook-events/${eventId}/replay`, {
    method: 'POST',
  })
}

export function getMockMode(tenant: TenantId): Promise<{ mode: MockMode }> {
  return request<{ mode: MockMode }>(`/mock-webhook/${tenant}/mode`, { cache: 'no-store' })
}

export function setMockMode(tenant: TenantId, mode: MockMode): Promise<{ mode: MockMode }> {
  return request<{ mode: MockMode }>(`/mock-webhook/${tenant}/mode`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ mode }),
  })
}

export function createTransfer(
  idempotencyKey: string,
  fromAccount: string,
  toAccount: string,
  amountCents: number,
): Promise<TransferResponse> {
  return request<TransferResponse>('/transfers', {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'Idempotency-Key': idempotencyKey,
    },
    body: JSON.stringify({
      from_account: fromAccount,
      to_account: toAccount,
      amount_cents: amountCents,
    }),
  })
}
