import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { useEffect, useState } from 'react'
import { Activity01Icon, AlertCircleIcon, ArrowUpRight01Icon, CheckmarkCircle02Icon, ChromeIcon, Layers01Icon, Mic01Icon, Queue01Icon, ServerStack01Icon, SubtitleIcon, TranslateIcon, UserCircleIcon, Video01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { Badge } from '@/components/ui/badge'
import { RecentJobs } from '@/components/recent-jobs'
import { HomeJobTrend } from '@/components/home-job-trend'
import type { DownloadsDay, JobDay } from '@/components/home-job-trend'
import { downloadBytes } from '@/lib/downloads'

export type JobActivity = Record<string, { active: number; running: number; queued: number }>
type DailyJobs = JobDay & { trend: JobDay[]; downloadsTrend: DownloadsDay[] }
type Service = { id: string; name: string; online: boolean; version?: string }
const number = new Intl.NumberFormat('id-ID')
const time = new Intl.DateTimeFormat('id-ID', { timeStyle: 'short', timeZone: 'Asia/Jakarta' })
const serviceProjects: Partial<Record<string, { icon: typeof ServerStack01Icon; github: string }>> = {
  kiyo: { icon: Video01Icon, github: 'https://github.com/treehog2/kukkiri' },
  restore: { icon: UserCircleIcon, github: 'https://github.com/sczhou/CodeFormer' },
  ffmate: { icon: Layers01Icon, github: 'https://github.com/welovemedia/ffmate' },
  browser: { icon: ChromeIcon, github: 'https://github.com/jlesage/docker-chromium' },
  whisper: { icon: Mic01Icon, github: 'https://github.com/ahmetoner/whisper-asr-webservice' },
  subtitles: { icon: SubtitleIcon, github: 'https://github.com/2lineofcode/PaTool/tree/master/deploy/subtitles' },
  translate: { icon: TranslateIcon, github: 'https://github.com/ggml-org/llama.cpp' },
}

export function HomeDashboard({ activity, services, checkedAt, downloadsBytes, serviceError }: {
  activity: JobActivity | null | undefined
  services?: Service[]
  checkedAt?: string
  downloadsBytes?: number | null
  serviceError: boolean
}) {
  const [today, setToday] = useState<DailyJobs | null>(null)
  const [summaryError, setSummaryError] = useState(false)
  useEffect(() => {
    const controller = new AbortController()
    let timer: number
    async function load() {
      try {
        const response = await fetch('/api/job-history/today', { signal: controller.signal, cache: 'no-store' })
        if (!response.ok) throw new Error()
        const counts: DailyJobs = await response.json()
        if (!controller.signal.aborted) { setToday(counts); setSummaryError(false) }
      } catch {
        if (!controller.signal.aborted) setSummaryError(true)
      }
      if (!controller.signal.aborted) timer = window.setTimeout(load, 15000)
    }
    void load()
    return () => { controller.abort(); clearTimeout(timer) }
  }, [])

  const queues = activity && Object.entries(activity).flatMap(([engine, queue]) => engine === 'workflow' ? [] : [queue])
  const cards = [
    { label: 'Job selesai', value: today?.completed, icon: CheckmarkCircle02Icon, detail: 'Hari ini · WIB', tone: 'positive' },
    { label: 'Sedang berjalan', value: queues?.reduce((total, queue) => total + queue.running, 0), icon: Activity01Icon, tone: 'active' },
    { label: 'Menunggu giliran', value: queues?.reduce((total, queue) => total + queue.queued, 0), icon: Queue01Icon },
    { label: 'Job gagal', value: today?.failed, icon: AlertCircleIcon, detail: 'Hari ini · WIB', tone: 'negative' },
  ]
  const online = services?.filter(service => service.online).length ?? 0

  return <div className="home-dashboard">
    <section aria-labelledby="home-summary">
      <h2 id="home-summary" className="home-summary-heading">Ringkasan</h2>
      <dl className="home-kpis">
        {cards.map(({ label, value, icon, detail, tone }) => <div className="home-kpi" key={label}>
          <dt>{label}<span className="home-kpi-icon" data-tone={tone}><HugeiconsIcon icon={icon} size={17} aria-hidden="true" /></span></dt>
          <dd>{value != null || (detail ? summaryError : activity === null) ? <strong>{value == null ? '—' : number.format(value)}</strong> : <Skeleton className="my-1 h-7 w-10" />}{detail && <span>{detail}</span>}</dd>
        </div>)}
      </dl>
      {summaryError && <p className="home-message" role="status">Ringkasan hari ini belum bisa diperbarui.</p>}
    </section>
    <div className="home-details">
      <div className="home-main-column">
        <HomeJobTrend trend={today?.trend} downloadsTrend={today?.downloadsTrend} downloadsBytes={downloadsBytes} unavailable={summaryError} />
        <RecentJobs />
      </div>
      <section className="home-detail" aria-labelledby="home-services">
        <header className="home-detail-heading">
          <h2 id="home-services">Services</h2>
          {!!services?.length && <Badge variant="outline" className={online === services.length ? 'status online' : 'status offline'}>{online}/{services.length} Online</Badge>}
        </header>
        {services?.length ? <ul>{services.map(service => {
          const project = serviceProjects[service.id]
          return <li className="home-engine" key={service.id}>
            <span className="app-icon" aria-hidden="true"><HugeiconsIcon icon={project?.icon ?? ServerStack01Icon} size={17} /></span>
            <div>
              <strong>{project ? <a
                className="inline-flex items-center gap-1 rounded-sm hover:underline focus-visible:underline"
                href={project.github}
                target="_blank"
                rel="noopener noreferrer"
                aria-label={`${service.name} di GitHub (tab baru)`}
              >
                {service.name}<HugeiconsIcon icon={ArrowUpRight01Icon} size={12} className="text-muted-foreground" aria-hidden="true" />
              </a> : service.name}</strong>
              {service.version && <span title={service.version}>{/^[a-f0-9]{20,}$/i.test(service.version) ? service.version.slice(0, 12) : service.version}</span>}
            </div>
            <Badge variant="outline" className={service.online ? 'status online' : 'status offline'}><i className="service-indicator" aria-hidden="true" />{service.online ? 'Online' : 'Offline'}</Badge>
          </li>
        })}</ul> : serviceError || services
          ? <p className="home-message" role="status">{serviceError ? 'Status layanan belum tersedia.' : 'Belum ada layanan.'}</p>
          : <LoadingSkeleton label="Memuat layanan…">
            {[1, 2, 3, 4, 5, 6].map(row => <div className="home-engine" key={row}>
              <Skeleton className="size-9" />
              <div className="grid gap-2"><Skeleton className="h-3 w-24" /><Skeleton className="h-2.5 w-14" /></div>
              <Skeleton className="ml-auto h-5 w-14" />
            </div>)}
          </LoadingSkeleton>}
        {checkedAt && <footer className="home-detail-footer">
          {downloadsBytes != null && <span title="Ukuran total file di Downloads">Downloads · {downloadBytes(downloadsBytes)}</span>}
          <time dateTime={checkedAt}>Diperbarui {time.format(new Date(checkedAt))} WIB</time>
        </footer>}
      </section>
    </div>
  </div>
}
