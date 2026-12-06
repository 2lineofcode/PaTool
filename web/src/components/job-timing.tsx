import { useEffect, useState } from 'react'
import type { ReactNode } from 'react'

export type JobTimes = {
  startedAt?: number
  finishedAt?: number
  durationMs?: number
}

const dateTime = new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'medium' })
const shortTime = new Intl.DateTimeFormat('id-ID', { timeStyle: 'medium' })
const runningStatuses = new Set(['running', 'cancelling', 'uploading', 'processing', 'RUNNING', 'PRE_PROCESSING', 'POST_PROCESSING'])

function duration(ms: number) {
  if (ms < 1000) return `${ms} ms`
  const seconds = Math.floor(ms / 1000)
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.floor(seconds / 60) % 60
  return [hours ? `${hours} jam` : '', minutes ? `${minutes} mnt` : '', `${seconds % 60} dtk`].filter(Boolean).join(' ')
}

export function ElapsedDuration({ startedAt, format }: { startedAt: number; format?: (ms: number) => string }) {
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(timer)
  }, [])
  const elapsed = Math.max(0, now - startedAt)
  if (format) return format(elapsed)
  return elapsed < 1000 ? '0 dtk' : duration(elapsed)
}

export function JobTiming({ job, sizeSummary, compact = false }: { job: JobTimes & { status?: string }; sizeSummary?: ReactNode; compact?: boolean }) {
  const { startedAt } = job
  const live = startedAt != null && job.finishedAt == null && runningStatuses.has(job.status ?? '')
  const value = job.durationMs != null ? duration(job.durationMs)
    : live ? <ElapsedDuration key={startedAt} startedAt={startedAt} /> : '—'
  const timestamp = (ms?: number) => ms == null ? '—' :
    <time dateTime={new Date(ms).toISOString()} title={compact ? dateTime.format(ms) : undefined}>{(compact ? shortTime : dateTime).format(ms)}</time>
  return <dl className="job-timing">
    <div><dt>Mulai</dt><dd>{timestamp(job.startedAt)}</dd></div>
    <div><dt>Selesai</dt><dd>{timestamp(job.finishedAt)}</dd></div>
    <div><dt>Durasi</dt><dd>{value}</dd></div>
    {sizeSummary && <div className="job-timing-size"><dt className="sr-only">Ukuran file</dt><dd>{sizeSummary}</dd></div>}
  </dl>
}
