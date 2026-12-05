import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'

const panels = { compress: 'Compress', subtitle: 'Subtitle', kiyo: 'Kiyo / LTX', keep: 'Restorasi wajah' } as const

export function JobLogPage({ query }: { query: string }) {
  const params = new URLSearchParams(query)
  const engine = params.get('engine')
  const id = params.get('id')
  const panel = engine && Object.hasOwn(panels, engine) ? panels[engine as keyof typeof panels] : null
  const [log, setLog] = useState<string | null>(null)
  const [error, setError] = useState('')
  const [copyStatus, setCopyStatus] = useState('')
  const logElement = useRef<HTMLPreElement>(null)

  useEffect(() => {
    if (!panel || !engine || !id) return
    const controller = new AbortController()
    async function load() {
      try {
        const response = await fetch(`/api/job-history/${engine}/${encodeURIComponent(id!)}/log`, { signal: controller.signal, cache: 'no-store' })
        if (!response.ok) throw new Error(response.status === 404 ? 'Log job tidak tersedia.' : 'Log gagal dimuat.')
        const content = await response.text()
        if (!controller.signal.aborted) setLog(content)
      } catch (e) {
        if (!controller.signal.aborted) setError(e instanceof Error ? e.message : 'Log gagal dimuat.')
      }
    }
    void load()
    return () => controller.abort()
  }, [engine, id, panel])

  async function copyLog() {
    if (log === null) return
    try {
      if (navigator.clipboard) {
        await navigator.clipboard.writeText(log)
        setCopyStatus('Log disalin.')
        return
      }
    } catch { /* The browser may deny clipboard access. */ }
    const selection = window.getSelection()
    const element = logElement.current
    if (selection && element) {
      const range = document.createRange()
      range.selectNodeContents(element)
      selection.removeAllRanges()
      selection.addRange(range)
      if (document.execCommand('copy')) {
        selection.removeAllRanges()
        setCopyStatus('Log disalin.')
        return
      }
    }
    setCopyStatus('Teks log dipilih. Gunakan menu Salin di perangkatmu.')
  }

  return <section aria-label="Log job">
    <div className="compress-heading">
      <Button variant="outline" asChild><a href={panel ? `#${engine}` : '#home'}>Kembali ke {panel ?? 'Home'}</a></Button>
      <div className="job-log-actions flex items-center gap-3">
        <span role="status">{copyStatus}</span>
        {log !== null && <Button variant="outline" onClick={() => void copyLog()}>Salin log</Button>}
      </div>
    </div>
    {!panel || !id ? <p role="alert">Job tidak valid.</p> : error ? <p role="alert" className="destructive">{error}</p> : log === null ? <p role="status">Memuat log…</p> :
      <pre ref={logElement} className="job-log" tabIndex={0} aria-label="Isi log">{log}</pre>}
  </section>
}
