import type { ReactNode } from 'react'

export type JobTimes = {
  startedAt?: number
  finishedAt?: number
  durationMs?: number
}

const dateTime = new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'medium' })

function duration(ms: number) {
  if (ms < 1000) return `${ms} ms`
  const seconds = Math.floor(ms / 1000)
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.floor(seconds / 60) % 60
  return [hours ? `${hours} jam` : '', minutes ? `${minutes} mnt` : '', `${seconds % 60} dtk`].filter(Boolean).join(' ')
}

export function JobTiming({ job, sizeSummary }: { job: JobTimes; sizeSummary?: ReactNode }) {
  return <dl className="job-timing">
    <div><dt>Mulai</dt><dd>{job.startedAt == null ? '—' : <time dateTime={new Date(job.startedAt).toISOString()}>{dateTime.format(job.startedAt)}</time>}</dd></div>
    <div><dt>Selesai</dt><dd>{job.finishedAt == null ? '—' : <time dateTime={new Date(job.finishedAt).toISOString()}>{dateTime.format(job.finishedAt)}</time>}</dd></div>
    <div><dt>Durasi</dt><dd>{job.durationMs == null ? '—' : duration(job.durationMs)}</dd></div>
    {sizeSummary && <div className="job-timing-size"><dt className="sr-only">Ukuran file</dt><dd>{sizeSummary}</dd></div>}
  </dl>
}
