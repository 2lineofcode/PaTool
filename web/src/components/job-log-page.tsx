import { LoadingLines } from '@/components/ui/skeleton'
import { useEffect, useRef, useState } from 'react'
import { Button } from '@/components/ui/button'

const panels = { compress: 'Compress', subtitle: 'Subtitle', kiyo: 'Kiyo / LTX', keep: 'Restorasi wajah' } as const

export function JobLogPage({ query }: { query: string }) {
  const params = new URLSearchParams(query)
  const engine = params.get('engine')
  const id = params.get('id')
  if (!engine || !Object.hasOwn(panels, engine) || !id) {
    const panel = engine && Object.hasOwn(panels, engine) ? panels[engine as keyof typeof panels] : null
    return <section aria-label="Log job">
      <div className="compress-heading"><Button variant="outline" asChild><a href={panel ? `#${engine}` : '#home'}>Kembali ke {panel ?? 'Home'}</a></Button></div>
      <p role="alert">Job tidak valid.</p>
    </section>
  }
  return <section aria-label="Log job"><JobLog engine={engine as keyof typeof panels} id={id} showBack /></section>
}

export function JobLog({ engine, id, fallback, showBack = false }: {
  engine?: keyof typeof panels; id?: string; fallback?: string; showBack?: boolean
}) {
  const [log, setLog] = useState<string | null>(null)
  const [missing, setMissing] = useState(!engine || !id)
  const [error, setError] = useState('')
  const [copyStatus, setCopyStatus] = useState('')
  const logElement = useRef<HTMLPreElement>(null)
  const content = missing && fallback ? fallback : log

  useEffect(() => {
    if (!engine || !id) return
    const controller = new AbortController()
    async function load() {
      try {
        const response = await fetch(`/api/job-history/${engine}/${encodeURIComponent(id!)}/log`, { signal: controller.signal, cache: 'no-store' })
        if (response.status === 404) {
          if (!controller.signal.aborted) setMissing(true)
          return
        }
        if (!response.ok) throw new Error('Log gagal dimuat.')
        const content = await response.text()
        if (!controller.signal.aborted) setLog(content)
      } catch (e) {
        if (!controller.signal.aborted) setError(e instanceof Error ? e.message : 'Log gagal dimuat.')
      }
    }
    void load()
    return () => controller.abort()
  }, [engine, id])

  async function copyLog() {
    if (content === null) return
    try {
      if (navigator.clipboard) {
        await navigator.clipboard.writeText(content)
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

  return <>
    {(showBack || content !== null) && <div className="compress-heading">
      {showBack && engine && <Button variant="outline" asChild><a href={`#${engine}`}>Kembali ke {panels[engine]}</a></Button>}
      <div className="job-log-actions flex items-center gap-3">
        <span role="status">{copyStatus}</span>
        {content !== null && <Button variant="outline" onClick={() => void copyLog()}>{missing ? 'Salin detail' : 'Salin log'}</Button>}
      </div>
    </div>}
    {missing && <p role="status" className="compress-hint">{fallback ? 'Log mesin tidak tersedia. Berikut detail yang tercatat di pipeline.' : 'Log job tidak tersedia.'}</p>}
    {error ? <p role="alert" className="destructive">{error}</p> : content !== null ?
      <pre ref={logElement} className="job-log" tabIndex={0} aria-label={missing ? 'Detail kegagalan' : 'Isi log'}>{content}</pre> :
      !missing && <LoadingLines label="Memuat log…" count={7} className="rounded-md border p-4" />}
  </>
}
