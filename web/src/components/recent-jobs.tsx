import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { useEffect, useState } from 'react'
import { ArrowRight01Icon, Layers01Icon, SubtitleIcon, UserCircleIcon, Video01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { Badge } from '@/components/ui/badge'
import { compressStatus } from '@/lib/compression'
import { subtitleJobStatus } from '@/lib/subtitle-jobs'

type Job = { id: string; engine: 'compress' | 'subtitle' | 'kiyo' | 'keep'; input: string; status: string; at: number }
const icons = { compress: Layers01Icon, subtitle: SubtitleIcon, kiyo: Video01Icon, keep: UserCircleIcon }
const labels = { compress: 'Compress', subtitle: 'Subtitle', kiyo: 'Kiyo / LTX', keep: 'Restorasi wajah' }
const restorationStatus = { queued: 'Antre', running: 'Memproses', cancelling: 'Membatalkan', cancelled: 'Dibatalkan', done: 'Selesai', error: 'Gagal', skipped: 'Dilewati' }
const statuses: Record<Job['engine'], Record<string, string>> = {
  compress: compressStatus,
  subtitle: subtitleJobStatus,
  kiyo: restorationStatus,
  keep: restorationStatus,
}

const dateTime = new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' })

export function RecentJobs() {
  const [jobs, setJobs] = useState<Job[] | null>(null)
  const [error, setError] = useState(false)

  useEffect(() => {
    const controller = new AbortController()
    let timer: number
    async function load() {
      try {
        const response = await fetch('/api/job-history/recent', { signal: controller.signal, cache: 'no-store' })
        if (!response.ok) throw new Error()
        const result: Job[] = await response.json()
        if (!controller.signal.aborted) { setJobs(result); setError(false) }
      } catch {
        if (!controller.signal.aborted) setError(true)
      }
      if (!controller.signal.aborted) timer = window.setTimeout(load, 15000)
    }
    void load()
    return () => { controller.abort(); clearTimeout(timer) }
  }, [])

  return <section className="home-detail" aria-labelledby="home-jobs">
    <header className="home-detail-heading"><h2 id="home-jobs">Job terbaru</h2></header>
    {error && <p className="home-message" role="status">Riwayat job belum bisa dimuat.</p>}
    {jobs?.map(job => <a className="home-job" href={`#${job.engine}`} key={`${job.engine}/${job.id}`}>
      <span className="app-icon" aria-hidden="true"><HugeiconsIcon icon={icons[job.engine]} size={18} /></span>
      <div className="home-job-name">
        <strong title={job.input}>{job.input.split('/').pop() || 'Job'}</strong>
        <div className="home-job-meta">
          <Badge variant="secondary">{labels[job.engine]}</Badge>
          {job.at > 0 && <time dateTime={new Date(job.at).toISOString()}>{dateTime.format(job.at)}</time>}
        </div>
      </div>
      <Badge variant="outline" className="job-status" data-state={job.status}>{statuses[job.engine][job.status] ?? job.status}</Badge>
      <HugeiconsIcon icon={ArrowRight01Icon} size={16} aria-hidden="true" />
    </a>)}
    {!error && (jobs === null ? <LoadingSkeleton label="Memuat riwayat…">
      {[1, 2, 3].map(row => <div className="home-job" key={row}>
        <Skeleton className="size-9" />
        <div className="grid gap-2"><Skeleton className="h-3 w-32" /><Skeleton className="h-2.5 w-20" /></div>
        <Skeleton className="ml-auto h-5 w-14" />
      </div>)}
    </LoadingSkeleton> : !jobs.length && <p className="home-message" role="status">Belum ada job.</p>)}
  </section>
}
