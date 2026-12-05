import { useEffect, useState } from 'react'
import type { ReactNode } from 'react'

export type JobTimes = {
  startedAt?: number
  finishedAt?: number
  durationMs?: number
}

const dateTime = new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'medium' })
const runningStatuses = new Set(['running', 'cancelling', 'uploading', 'processing', 'RUNNING', 'PRE_PROCESSING', 'POST_PROCESSING'])

function duration(ms: number) {
  if (ms < 1000) return `${ms} ms`
  const seconds = Math.floor(ms / 1000)
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.floor(seconds / 60) % 60
  return [hours ? `${hours} jam` : '', minutes ? `${minutes} mnt` : '', `${seconds % 60} dtk`].filter(Boolean).join(' ')
}

function ElapsedDuration({ startedAt }: { startedAt: number }) {
  const [now, setNow] = useState(Date.now)
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(timer)
  }, [])
  const elapsed = Math.max(0, now - startedAt)
  return elapsed < 1000 ? '0 dtk' : duration(elapsed)
}

export function JobTiming({ job, sizeSummary }: { job: JobTimes & { status?: string }; sizeSummary?: ReactNode }) {
  const { startedAt } = job
  const live = startedAt != null && job.finishedAt == null && runningStatuses.has(job.status ?? '')
  const value = job.durationMs != null ? duration(job.durationMs)
    : live ? <ElapsedDuration key={startedAt} startedAt={startedAt} /> : '—'
  return <dl className="job-timing">
    <div><dt>Mulai</dt><dd>{job.startedAt == null ? '—' : <time dateTime={new Date(job.startedAt).toISOString()}>{dateTime.format(job.startedAt)}</time>}</dd></div>
    <div><dt>Selesai</dt><dd>{job.finishedAt == null ? '—' : <time dateTime={new Date(job.finishedAt).toISOString()}>{dateTime.format(job.finishedAt)}</time>}</dd></div>
    <div><dt>Durasi</dt><dd>{value}</dd></div>
    {sizeSummary && <div className="job-timing-size"><dt className="sr-only">Ukuran file</dt><dd>{sizeSummary}</dd></div>}
  </dl>
}
