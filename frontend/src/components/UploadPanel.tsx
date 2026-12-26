import { useEffect, useMemo, useRef, useState } from 'react'
import {
  Download,
  FileText,
  TriangleAlert,
  Upload,
  X,
} from 'lucide-react'
import { ApiError, errorReportUrl, getBatchProgress, uploadBatch } from '../api'
import {
  cx,
  formatBytes,
  formatClock,
  formatElapsed,
  formatNumber,
  newIdempotencyKey,
  sleep,
} from '../format'
import type { BatchProgress, BatchStatus, TenantId } from '../types'
import { tenantName } from '../types'
import { Badge, batchTone, SectionHeader, Spinner } from './ui'

const STORAGE_KEY = 'pulsepay.batches.v1'
const REQUIRED_HEADER = 'external_ref,recipient_account_id,amount_cents,updated_at'
const MAX_UPLOAD_BYTES = 100 * 1024 * 1024

interface StoredBatch {
  id: number
  tenant: TenantId
  filename: string
  totalRows: number | null
  status: BatchStatus
  rowsProcessed: number
  errorCount: number
  createdAt: number
  durationMs?: number
}

interface UploadPanelProps {
  tenant: TenantId
  pushToast: (message: string, tone?: 'success' | 'error' | 'info') => void
}

function loadStoredBatches(): StoredBatch[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return []
    const parsed: unknown = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed.filter(
      (b): b is StoredBatch =>
        typeof b === 'object' &&
        b !== null &&
        typeof (b as StoredBatch).id === 'number' &&
        typeof (b as StoredBatch).tenant === 'string' &&
        typeof (b as StoredBatch).createdAt === 'number',
    )
  } catch {
    return []
  }
}

async function inspectFile(file: File): Promise<{ rows: number; headerError: string | null }> {
  const headBuffer = await file.slice(0, 4096).arrayBuffer()
  const headText = new TextDecoder().decode(headBuffer)
  const firstLine = headText.split(/\r?\n/, 1)[0] ?? ''
  const normalized = firstLine
    .replace(/^\uFEFF/, '')
    .split(',')
    .map((field) => field.trim())
    .join(',')
  if (normalized !== REQUIRED_HEADER) {
    return {
      rows: 0,
      headerError: `Invalid CSV header. Expected: ${REQUIRED_HEADER}`,
    }
  }
  return { rows: await countDataRows(file), headerError: null }
}

async function countDataRows(file: File): Promise<number> {
  const chunkSize = 2 * 1024 * 1024
  let newlines = 0
  let lastByte = 0
  for (let offset = 0; offset < file.size; offset += chunkSize) {
    const buffer = new Uint8Array(
      await file.slice(offset, offset + chunkSize).arrayBuffer(),
    )
    for (let i = 0; i < buffer.length; i++) {
      if (buffer[i] === 10) newlines++
    }
    if (buffer.length > 0) lastByte = buffer[buffer.length - 1]
    // Yield occasionally so large files don't freeze the UI thread.
    if (offset % (chunkSize * 4) === 0) await sleep(0)
  }
  if (file.size === 0) return 0
  const endsWithNewline = lastByte === 10 || lastByte === 13
  // Subtract the header line.
  return Math.max(0, newlines - 1 + (endsWithNewline ? 0 : 1))
}

function isTerminal(status: BatchStatus): boolean {
  return status === 'COMPLETED' || status === 'FAILED'
}

export function UploadPanel({ tenant, pushToast }: UploadPanelProps) {
  const [allBatches, setAllBatches] = useState<StoredBatch[]>(loadStoredBatches)
  const [activeBatchId, setActiveBatchId] = useState<number | null>(null)
  const [file, setFile] = useState<File | null>(null)
  const [meta, setMeta] = useState<{ rows: number } | null>(null)
  const [counting, setCounting] = useState(false)
  const [fileError, setFileError] = useState<string | null>(null)
  const [uploadError, setUploadError] = useState<string | null>(null)
  const [uploading, setUploading] = useState(false)
  const [dragging, setDragging] = useState(false)
  const [fileInputKey, setFileInputKey] = useState(0)
  const [progress, setProgress] = useState<BatchProgress | null>(null)
  const [pollError, setPollError] = useState<string | null>(null)
  const [telemetry, setTelemetry] = useState<{
    throughput: number | null
    elapsedMs: number | null
  }>({ throughput: null, elapsedMs: null })

  const inputRef = useRef<HTMLInputElement>(null)
  const inspectSeq = useRef(0)
  const uploadKeyRef = useRef('')

  const tenantBatches = useMemo(
    () =>
      allBatches
        .filter((b) => b.tenant === tenant)
        .sort((a, b) => b.createdAt - a.createdAt),
    [allBatches, tenant],
  )
  const activeBatch =
    allBatches.find((b) => b.id === activeBatchId && b.tenant === tenant) ?? null

  // Persist batch history (metadata only) so progress can resume after reload.
  useEffect(() => {
    try {
      const trimmed = [...allBatches]
        .sort((a, b) => b.createdAt - a.createdAt)
        .slice(0, 60)
      localStorage.setItem(STORAGE_KEY, JSON.stringify(trimmed))
    } catch {
      // Storage may be unavailable (private mode); history is a convenience.
    }
  }, [allBatches])

  // Select the newest in-flight batch (or latest finished) when the tenant mounts.
  useEffect(() => {
    const list = allBatches.filter((b) => b.tenant === tenant)
    const preferred =
      list.find((b) => b.status === 'PENDING' || b.status === 'INGESTING') ?? list[0]
    setActiveBatchId(preferred ? preferred.id : null)
    // Intentionally runs only when the panel's tenant changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tenant])

  // Poll progress for the selected batch until it reaches a terminal state.
  useEffect(() => {
    if (!activeBatch) {
      setProgress(null)
      setTelemetry({ throughput: null, elapsedMs: null })
      return
    }

    const batchId = activeBatch.id
    const startedAt = activeBatch.createdAt
    setPollError(null)
    setProgress({
      id: batchId,
      status: activeBatch.status,
      rows_processed: activeBatch.rowsProcessed,
      error_count: activeBatch.errorCount,
    })

    if (isTerminal(activeBatch.status)) {
      const duration = typeof activeBatch.durationMs === 'number' ? activeBatch.durationMs : null
      setTelemetry({
        elapsedMs: duration,
        throughput:
          duration && duration > 0
            ? activeBatch.rowsProcessed / (duration / 1000)
            : null,
      })
      return
    }

    let cancelled = false
    let timer = 0
    const samples: Array<{ t: number; rows: number }> = []
    setTelemetry({ throughput: null, elapsedMs: Math.max(0, Date.now() - startedAt) })

    const tick = async () => {
      try {
        const next = await getBatchProgress(tenant, batchId)
        if (cancelled) return
        setProgress(next)
        setPollError(null)

        const now = Date.now()
        const elapsed = Math.max(0, now - startedAt)
        const terminal = isTerminal(next.status)

        samples.push({ t: now, rows: next.rows_processed })
        while (samples.length > 1 && now - samples[0].t > 5000) samples.shift()
        let rate: number | null = null
        if (samples.length > 1) {
          const first = samples[0]
          const last = samples[samples.length - 1]
          const dt = (last.t - first.t) / 1000
          if (dt > 0) rate = Math.max(0, (last.rows - first.rows) / dt)
        }

        if (terminal) {
          setAllBatches((prev) =>
            prev.map((b) =>
              b.id === batchId
                ? {
                    ...b,
                    status: next.status,
                    rowsProcessed: next.rows_processed,
                    errorCount: next.error_count,
                    durationMs: elapsed,
                  }
                : b,
            ),
          )
          setTelemetry({
            elapsedMs: elapsed,
            throughput: elapsed > 0 ? next.rows_processed / (elapsed / 1000) : null,
          })
        } else {
          setAllBatches((prev) =>
            prev.map((b) =>
              b.id === batchId
                ? {
                    ...b,
                    status: next.status,
                    rowsProcessed: next.rows_processed,
                    errorCount: next.error_count,
                  }
                : b,
            ),
          )
          setTelemetry({ throughput: rate, elapsedMs: elapsed })
          timer = window.setTimeout(tick, 750)
        }
      } catch (err) {
        if (cancelled) return
        // A 404 means the batch row no longer exists (e.g. the dev DB was
        // reset). Stop polling instead of retrying forever.
        if (err instanceof ApiError && err.status === 404) {
          setPollError(
            `Batch #${batchId} was not found on the server — the database was probably reset. Clear history and upload again.`,
          )
          return
        }
        setPollError(
          `Progress poll failed: ${err instanceof Error ? err.message : 'lost connection'}. Retrying…`,
        )
        timer = window.setTimeout(tick, 1500)
      }
    }

    void tick()
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
    // Re-run only when the selected batch or tenant changes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeBatchId, tenant])

  async function handleFile(next: File | null) {
    const seq = ++inspectSeq.current
    setFileError(null)
    setUploadError(null)

    if (!next) {
      setFile(null)
      setMeta(null)
      setCounting(false)
      return
    }
    if (!next.name.toLowerCase().endsWith('.csv')) {
      setFile(null)
      setMeta(null)
      setCounting(false)
      setFileError('Please choose a .csv file.')
      setFileInputKey((k) => k + 1)
      return
    }
    if (next.size === 0) {
      setFile(null)
      setMeta(null)
      setCounting(false)
      setFileError('This file is empty.')
      setFileInputKey((k) => k + 1)
      return
    }
    if (next.size > MAX_UPLOAD_BYTES) {
      setFile(null)
      setMeta(null)
      setCounting(false)
      setFileError(
        `This file is ${formatBytes(next.size)}. Uploads are limited to 100 MB.`,
      )
      setFileInputKey((k) => k + 1)
      return
    }

    setFile(next)
    setMeta(null)
    setCounting(true)
    uploadKeyRef.current = newIdempotencyKey('batch')

    try {
      const result = await inspectFile(next)
      if (seq !== inspectSeq.current) return
      if (result.headerError) {
        setFile(null)
        setMeta(null)
        setCounting(false)
        setFileError(result.headerError)
        setFileInputKey((k) => k + 1)
        return
      }
      if (result.rows === 0) {
        setFile(null)
        setMeta(null)
        setCounting(false)
        setFileError('No data rows found below the header.')
        setFileInputKey((k) => k + 1)
        return
      }
      setMeta({ rows: result.rows })
      setCounting(false)
    } catch {
      if (seq !== inspectSeq.current) return
      setFile(null)
      setMeta(null)
      setCounting(false)
      setFileError('Could not read this file.')
      setFileInputKey((k) => k + 1)
    }
  }

  function clearHistory() {
    setAllBatches([])
    setActiveBatchId(null)
    setProgress(null)
    setPollError(null)
    setTelemetry({ throughput: null, elapsedMs: null })
    try {
      localStorage.removeItem(STORAGE_KEY)
    } catch {
      // Storage may be unavailable; state is already cleared for this tab.
    }
    pushToast('Local batch history cleared', 'info')
  }

  function clearFile() {
    inspectSeq.current++
    setFile(null)
    setMeta(null)
    setCounting(false)
    setFileError(null)
    setUploadError(null)
    setFileInputKey((k) => k + 1)
  }

  function openPicker() {
    inputRef.current?.click()
  }

  async function handleUpload() {
    if (!file || !meta || uploading || counting) return
    setUploading(true)
    setUploadError(null)
    try {
      const res = await uploadBatch(tenant, file, uploadKeyRef.current)
      const record: StoredBatch = {
        id: res.id,
        tenant,
        filename: file.name,
        totalRows: meta.rows,
        status: 'PENDING',
        rowsProcessed: 0,
        errorCount: 0,
        createdAt: Date.now(),
      }
      setAllBatches((prev) => [record, ...prev.filter((b) => b.id !== res.id)])
      setActiveBatchId(res.id)
      setProgress(null)
      setTelemetry({ throughput: null, elapsedMs: null })
      setFile(null)
      setMeta(null)
      setFileInputKey((k) => k + 1)
      pushToast(
        `Batch #${res.id} accepted — ingesting ${formatNumber(meta.rows)} rows`,
        'success',
      )
    } catch (err) {
      const message = err instanceof Error ? err.message : 'Upload failed'
      setUploadError(message)
      pushToast(`Upload failed: ${message}`, 'error')
    } finally {
      setUploading(false)
    }
  }

  const status: BatchStatus = progress?.status ?? activeBatch?.status ?? 'PENDING'
  const rowsProcessed = progress?.rows_processed ?? activeBatch?.rowsProcessed ?? 0
  const errorCount = progress?.error_count ?? activeBatch?.errorCount ?? 0
  const totalRows = activeBatch?.totalRows ?? null
  const pct =
    status === 'COMPLETED'
      ? 100
      : totalRows && totalRows > 0
        ? Math.min(100, (rowsProcessed / totalRows) * 100)
        : 0
  const uploadingIdle = !file || !meta || counting || !!fileError

  return (
    <section id="ingestion" className="section">
      <SectionHeader
        eyebrow="01 · Ingestion"
        title="Batch upload & live progress"
        description={`Stream a CSV of up to 500,000 rows into ${tenantName(tenant)}. Invalid rows are captured without failing the batch and every upload is protected by an idempotency key.`}
      />

      <div className="card upload-card">
        <input
          ref={inputRef}
          key={fileInputKey}
          type="file"
          accept=".csv,text/csv"
          className="sr-only"
          onChange={(e) => {
            const picked = e.target.files?.[0] ?? null
            void handleFile(picked)
          }}
        />

        <div
          className={cx(
            'dropzone',
            dragging && 'is-dragging',
            file && 'has-file',
          )}
          role="button"
          tabIndex={0}
          aria-label={file ? 'Choose a different CSV file' : 'Choose a CSV file to upload'}
          onClick={openPicker}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ' ') {
              e.preventDefault()
              openPicker()
            }
          }}
          onDragOver={(e) => {
            e.preventDefault()
            setDragging(true)
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={(e) => {
            e.preventDefault()
            setDragging(false)
            const dropped = e.dataTransfer.files?.[0] ?? null
            void handleFile(dropped)
          }}
        >
          {file ? (
            <div className="file-row">
              <div className="file-row__icon">
                <FileText size={20} />
              </div>
              <div className="file-row__body">
                <div className="file-row__name">{file.name}</div>
                <div className="file-row__meta">
                  <span className="mono">{formatBytes(file.size)}</span>
                  <span className="dot-sep" />
                  {counting ? (
                    <span className="inline-loading">
                      <Spinner size={11} /> Counting rows…
                    </span>
                  ) : meta ? (
                    <span className="mono">{formatNumber(meta.rows)} data rows</span>
                  ) : (
                    <span>Ready</span>
                  )}
                </div>
              </div>
              <button
                type="button"
                className="icon-btn"
                aria-label="Remove selected file"
                onClick={(e) => {
                  e.stopPropagation()
                  clearFile()
                }}
              >
                <X size={16} />
              </button>
            </div>
          ) : (
            <>
              <div className="dropzone__icon">
                <Upload size={22} />
              </div>
              <div className="dropzone__title">
                Drop a payout CSV here, or <span>browse</span>
              </div>
              <div className="dropzone__hint">
                Up to 100 MB · header:{' '}
                <code>external_ref, recipient_account_id, amount_cents, updated_at</code>
              </div>
            </>
          )}
        </div>

        {fileError ? (
          <div className="form-error" role="alert">
            <TriangleAlert size={14} />
            {fileError}
          </div>
        ) : null}
        {uploadError ? (
          <div className="form-error" role="alert">
            <TriangleAlert size={14} />
            {uploadError}
          </div>
        ) : null}

        <div className="upload-actions">
          <button
            type="button"
            className="btn btn--primary"
            onClick={() => void handleUpload()}
            disabled={uploadingIdle || uploading || counting}
          >
            {uploading ? <Spinner size={14} /> : <Upload size={15} />}
            {uploading ? 'Uploading…' : 'Upload batch'}
          </button>
          {file ? (
            <button
              type="button"
              className="btn btn--ghost"
              onClick={clearFile}
              disabled={uploading}
            >
              Clear
            </button>
          ) : null}
          <span className="hint upload-hint">
            Idempotency-Key is generated per selected file and reused on retry.
          </span>
        </div>

        {activeBatch ? (
          <div className="batch-monitor">
            <div className="batch-monitor__head">
              <div>
                <div className="batch-monitor__eyebrow">
                  <span>Batch #{activeBatch.id}</span>
                  <span className="dot-sep" />
                  <span>{formatClock(activeBatch.createdAt)}</span>
                </div>
                <div className="batch-monitor__title">
                  <span className="batch-file">{activeBatch.filename}</span>
                  <Badge tone={batchTone(status)} pulse={!isTerminal(status)}>
                    {status}
                  </Badge>
                </div>
              </div>
              <a
                className="btn btn--ghost btn--sm"
                href={errorReportUrl(tenant, activeBatch.id)}
                download={`batch-${activeBatch.id}-errors.csv`}
              >
                <Download size={14} />
                Error CSV
                {errorCount > 0 ? <span className="btn-count">{errorCount}</span> : null}
              </a>
            </div>

            <div className="progress-meta">
              <span>
                {status === 'PENDING'
                  ? 'Waiting for the worker…'
                  : status === 'INGESTING'
                    ? `Ingesting ${formatNumber(rowsProcessed)}${totalRows ? ` of ${formatNumber(totalRows)}` : ''} rows`
                    : status === 'COMPLETED'
                      ? 'Batch ingested — payouts are being settled'
                      : 'Batch failed'}
              </span>
              <span className="mono">
                {status === 'COMPLETED'
                  ? '100.0%'
                  : totalRows
                    ? `${pct.toFixed(1)}%`
                    : `${formatNumber(rowsProcessed)} rows`}
              </span>
            </div>
            <div
              className={cx(
                'progress',
                status === 'COMPLETED' && 'progress--done',
                status === 'FAILED' && 'progress--failed',
                (status === 'PENDING' || status === 'INGESTING') && 'progress--active',
              )}
              role="progressbar"
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={Math.round(pct)}
              aria-label="Batch ingestion progress"
            >
              <div className="progress__fill" style={{ width: `${pct}%` }} />
            </div>

            <div className="stat-strip">
              <div className="stat-tile">
                <span className="stat-tile__label">Rows processed</span>
                <strong className="stat-tile__value mono">{formatNumber(rowsProcessed)}</strong>
                <span className="stat-tile__sub mono">
                  {totalRows ? `of ${formatNumber(totalRows)} rows` : 'total pending'}
                </span>
              </div>
              <div className="stat-tile">
                <span className="stat-tile__label">Errors captured</span>
                <strong
                  className={cx(
                    'stat-tile__value mono',
                    errorCount > 0 && 'text-danger',
                  )}
                >
                  {formatNumber(errorCount)}
                </strong>
                <span className="stat-tile__sub">saved to error report</span>
              </div>
              <div className="stat-tile">
                <span className="stat-tile__label">Throughput</span>
                <strong className="stat-tile__value mono">
                  {telemetry.throughput !== null
                    ? `${formatNumber(Math.round(telemetry.throughput))} rows/s`
                    : '—'}
                </strong>
                <span className="stat-tile__sub">rolling window</span>
              </div>
              <div className="stat-tile">
                <span className="stat-tile__label">Elapsed</span>
                <strong className="stat-tile__value mono">
                  {formatElapsed(telemetry.elapsedMs)}
                </strong>
                <span className="stat-tile__sub">since batch creation</span>
              </div>
            </div>

            {pollError ? (
              <div className="inline-warn" role="status">
                <TriangleAlert size={14} />
                {pollError}
              </div>
            ) : null}
          </div>
        ) : null}

        {tenantBatches.length > 0 ? (
          <div className="recent-batches">
            <div className="recent-batches__head">
              <span className="recent-batches__title">
                Recent batches
                <span className="mono">{tenantBatches.length}</span>
              </span>
              <button
                type="button"
                className="link-btn"
                onClick={clearHistory}
              >
                Clear history
              </button>
            </div>
            <div className="batch-list">
              {tenantBatches.slice(0, 6).map((batch) => (
                <button
                  type="button"
                  key={batch.id}
                  className={cx(
                    'batch-item',
                    activeBatch?.id === batch.id && 'is-active',
                  )}
                  onClick={() => setActiveBatchId(batch.id)}
                >
                  <span className="mono batch-item__id">#{batch.id}</span>
                  <span className="batch-item__name" title={batch.filename}>
                    {batch.filename}
                  </span>
                  <Badge tone={batchTone(batch.status)}>{batch.status}</Badge>
                  <span className="mono batch-item__rows">
                    {formatNumber(batch.rowsProcessed)} rows
                  </span>
                  {batch.errorCount > 0 ? (
                    <Badge tone="danger">{batch.errorCount} err</Badge>
                  ) : null}
                </button>
              ))}
            </div>
          </div>
        ) : null}
      </div>
    </section>
  )
}
