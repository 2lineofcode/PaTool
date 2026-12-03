import { useEffect, useState } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { GpuIcon } from '@hugeicons/core-free-icons'
import { downloadBytes } from '@/lib/downloads'

type Metrics = { networkDownloadBps: number | null; networkUploadBps: number | null; networkInterface?: string; vramUsedMiB: number | null; vramTotalMiB: number | null; cpu: number | null; gpu: number | null; gpuName?: string; ram: number | null; disk: number | null }
const labels = [ ['cpu', 'CPU'], ['gpu', 'GPU'], ['vramUsedMiB', 'VRAM'], ['ram', 'RAM'], ['disk', 'Disk /'] ] as const

export function ServerFooter() {
  const [metrics, setMetrics] = useState<Metrics | null>(null)
  useEffect(() => {
    const controller = new AbortController()
    let timer: number | undefined
    async function update() {
      try {
        const response = await fetch('/api/metrics', { signal: controller.signal, cache: 'no-store' })
        if (!response.ok) throw new Error('Metrics unavailable')
        const data: Metrics = await response.json()
        if (!controller.signal.aborted) setMetrics(data)
      } catch {
        if (!controller.signal.aborted) setMetrics(null)
      } finally {
        if (!controller.signal.aborted) timer = window.setTimeout(update, 2000)
      }
    }
    void update()
    return () => { controller.abort(); window.clearTimeout(timer) }
  }, [])
  return <footer className="server-footer" aria-label="Penggunaan resource server">
    {metrics?.gpuName && <span className="server-footer-gpu" title={metrics.gpuName}>
      <HugeiconsIcon icon={GpuIcon} size={16} aria-hidden="true" />
      <span>{metrics.gpuName}</span>
    </span>}
    <dl>{labels.map(([key, label]) => {
      const value = metrics?.[key]
      const total = metrics?.vramTotalMiB
      const display = typeof value === 'number' && Number.isFinite(value)
        ? key === 'vramUsedMiB'
          ? typeof total === 'number' && Number.isFinite(total) && total > 0 ? `${(value / 1024).toFixed(1)} / ${(total / 1024).toFixed(1)} GiB` : '—'
          : `${Math.round(value)}%`
        : '—'
      return <div key={key} title={key === 'disk' ? 'Penggunaan filesystem root server' : `Penggunaan ${label} server`}><dt>{label}</dt><dd>{display}</dd></div>
    })}{([['networkDownloadBps', '↓', 'Download'], ['networkUploadBps', '↑', 'Upload']] as const).map(([key, arrow, label]) => {
      const value = metrics?.[key]
      const display = typeof value === 'number' && Number.isFinite(value) && value >= 0 ? `${downloadBytes(value)}/s` : '—'
      return <div key={key} title={`${label} jaringan server${metrics?.networkInterface ? ` · ${metrics.networkInterface}` : ''}`}><dt><span aria-hidden="true">{arrow}</span><span className="sr-only">{label}</span></dt><dd>{display}</dd></div>
    })}</dl>
  </footer>
}
