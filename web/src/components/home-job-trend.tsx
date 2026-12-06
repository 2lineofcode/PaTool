import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { useMemo, useState } from 'react'
import type { CSSProperties, KeyboardEvent, ReactNode } from 'react'
import { Button } from '@/components/ui/button'
import { DownloadsTrendLine } from '@/components/downloads-trend-line'
import { downloadBytes } from '@/lib/downloads'

export type JobDay = { date: string; completed: number; failed: number }
export type DownloadsDay = { date: string; bytes: number }
const ranges = [7, 14, 30] as const
const number = new Intl.NumberFormat('id-ID')
const date = new Intl.DateTimeFormat('id-ID', { day: 'numeric', month: 'short', timeZone: 'UTC' })
const dayName = new Intl.DateTimeFormat('id-ID', { weekday: 'short', day: 'numeric', month: 'short', timeZone: 'UTC' })
const totalJobs = (day: JobDay) => day.completed + day.failed

export function HomeJobTrend({ trend, downloadsTrend, downloadsBytes, unavailable }: {
  trend?: JobDay[]
  downloadsTrend?: DownloadsDay[]
  downloadsBytes?: number | null
  unavailable: boolean
}) {
  const [range, setRange] = useState<number>(14)
  const [selected, setSelected] = useState<string>()
  const [hovered, setHovered] = useState<string>()
  const days = trend?.slice(-range) ?? []
  const last = days.at(-1)
  const focused = days.find(day => day.date === selected) ?? last
  const detail = days.find(day => day.date === hovered) ?? focused
  const max = Math.ceil(Math.max(2, ...days.map(totalJobs)) / 2) * 2
  const total = days.reduce((count, day) => count + totalJobs(day), 0)
  const storage = useMemo(() => {
    const sizes = new Map(downloadsTrend?.map(day => [day.date, day.bytes]))
    const values = trend?.slice(-range).map(day => sizes.get(day.date) ?? null) ?? []
    const maximum = Math.max(0, ...values.map(value => value ?? 0))
    return { values, max: Math.max(2, maximum), hasSamples: values.some(value => value !== null) }
  }, [trend, downloadsTrend, range])
  const selectedSize = downloadsTrend?.find(day => day.date === detail?.date)
  const previousSize = selectedSize && downloadsTrend?.findLast(day => day.date < selectedSize.date)
  const delta = selectedSize && previousSize ? selectedSize.bytes - previousSize.bytes : undefined
  const currentSize = downloadsBytes ?? downloadsTrend?.at(-1)?.bytes

  function moveFocus(event: KeyboardEvent<HTMLButtonElement>, index: number) {
    const next = event.key === 'ArrowLeft' ? index - 1 : event.key === 'ArrowRight' ? index + 1
      : event.key === 'Home' ? 0 : event.key === 'End' ? days.length - 1 : undefined
    if (next === undefined || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
    event.preventDefault()
    setHovered(undefined)
    event.currentTarget.parentElement?.querySelectorAll<HTMLButtonElement>('button')[Math.max(0, Math.min(days.length - 1, next))]?.focus()
  }

  function plot(label: string, scale: string[], describe: (day: JobDay, index: number) => string, bar?: (day: JobDay) => ReactNode, line?: ReactNode) {
    return <div className="trend-plot">
      <div className="trend-axis" aria-hidden="true">{scale.map((tick, index) => <span key={index}>{tick}</span>)}</div>
      <div className="trend-grid">
        <div className="trend-guides" aria-hidden="true"><span /><span /><span /></div>
        {line}
        <div className="trend-days" role="group" aria-label={label} style={{ '--trend-days': days.length } as CSSProperties} onPointerLeave={() => setHovered(undefined)}>
          {days.map((day, index) => <button key={day.date} type="button" className="trend-day" data-current={day.date === detail?.date}
            tabIndex={day.date === focused?.date ? 0 : -1}
            aria-label={`${dayName.format(new Date(day.date))} WIB, ${describe(day, index)}`}
            onPointerEnter={() => setHovered(day.date)}
            onFocus={() => { setSelected(day.date); setHovered(undefined) }}
            onClick={() => setSelected(day.date)}
            onKeyDown={event => moveFocus(event, index)}>{bar?.(day)}</button>)}
        </div>
        <div className="trend-dates" aria-hidden="true">{Array.from(new Set([0, Math.floor(days.length / 2), days.length - 1])).map(index =>
          <span key={days[index].date}>{date.format(new Date(days[index].date))}</span>)}</div>
      </div>
    </div>
  }

  return <section className="home-detail home-trend" aria-labelledby="home-trend">
    <header className="home-detail-heading">
      <h2 id="home-trend">Tren</h2>
      <div className="trend-range" role="group" aria-label="Periode tren">
        {ranges.map(days => <Button key={days} size="sm" variant={days === range ? 'secondary' : 'ghost'} aria-pressed={days === range}
          onClick={() => { setRange(days); setSelected(undefined); setHovered(undefined) }}>{days} hari</Button>)}
      </div>
    </header>
    {detail ? <div className="trend-panels">
      <div className="trend-body">
        <div className="trend-overview">
          <div><strong>{number.format(total)}</strong><span>Job selesai dan gagal</span></div>
          <div className="trend-detail">
            <time dateTime={detail.date}>{dayName.format(new Date(detail.date))} · WIB</time>
            <span><b data-series="completed">{number.format(detail.completed)}</b> selesai <span aria-hidden="true">·</span> <b data-series="failed">{number.format(detail.failed)}</b> gagal</span>
          </div>
        </div>
        {plot('Job per hari', [number.format(max), number.format(max / 2), '0'],
          day => `${day.completed} selesai, ${day.failed} gagal`,
          day => <span className="trend-stack" aria-hidden="true">
            <span data-series="failed" style={{ height: `${day.failed / max * 100}%` }} />
            <span data-series="completed" style={{ height: `${day.completed / max * 100}%` }} />
          </span>)}
        <div className="trend-legend"><span><i data-series="completed" />Selesai</span><span><i data-series="failed" />Gagal</span></div>
      </div>
      <div className="trend-body">
        <div className="trend-overview">
          <div><strong>{currentSize == null ? '—' : downloadBytes(currentSize)}</strong><span>Ukuran Downloads</span></div>
          <div className="trend-detail">
            <time dateTime={detail.date}>{dayName.format(new Date(detail.date))} · WIB</time>
            <span>{selectedSize ? downloadBytes(selectedSize.bytes) : 'Belum tercatat'}
              {delta !== undefined && delta !== 0 && ` · ${delta > 0 ? '+' : '−'}${downloadBytes(Math.abs(delta))}`}
            </span>
          </div>
        </div>
        {plot('Ukuran Downloads per hari', storage.hasSamples ? [downloadBytes(storage.max), downloadBytes(storage.max / 2), '0 B'] : ['', '', '0 B'],
          (_, index) => storage.values[index] == null ? 'belum tercatat' : downloadBytes(storage.values[index]!),
          undefined, <DownloadsTrendLine values={storage.values} max={storage.max} />)}
        <div className="trend-legend"><span><i data-series="downloads" />Ukuran tercatat</span></div>
      </div>
    </div> : unavailable || trend ? <p className="home-message" role="status">Data tren belum tersedia.</p>
      : <LoadingSkeleton label="Memuat tren…" className="trend-panels">
        {[1, 2].map(panel => <div className="trend-body" key={panel}>
          <Skeleton className="mb-4 h-6 w-24" />
          <div className="flex h-36 items-end gap-2 border-b">
            {[26, 42, 31, 55, 39, 62, 46, 74, 68].map(height =>
              <Skeleton key={height} className="flex-1 rounded-b-none" style={{ height: `${height}%` }} />
            )}
          </div>
        </div>)}
      </LoadingSkeleton>}
  </section>
}
