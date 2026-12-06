import { LoadingLines } from '@/components/ui/skeleton'
import { useEffect, useState } from 'react'
import { Input } from '@/components/ui/input'
import { parseSubtitleCues } from '@/lib/subtitles'

const maxPreviewSize = 5 * 1024 * 1024

export function SubtitleViewer({ path, size }: { path: string; size?: number }) {
  const [cues, setCues] = useState<ReturnType<typeof parseSubtitleCues> | null>(null)
  const [error, setError] = useState('')
  const [search, setSearch] = useState('')
  useEffect(() => {
    const controller = new AbortController()
    async function load() {
      if (size !== undefined && size > maxPreviewSize) throw new Error('Batas preview subtitle 5 MiB.')
      const response = await fetch(`/api/files/download?${new URLSearchParams({ path })}`, {
        signal: controller.signal,
        headers: size === undefined ? { Range: `bytes=0-${maxPreviewSize}` } : undefined,
      })
      if (!response.ok) throw new Error('Subtitle tidak bisa dibuka.')
      const blob = await response.blob()
      if (blob.size > maxPreviewSize) throw new Error('Batas preview subtitle 5 MiB.')
      const result = parseSubtitleCues(await blob.text())
      if (!controller.signal.aborted) setCues(result)
    }
    load().catch(e => { if (!controller.signal.aborted) setError(e.message) })
    return () => controller.abort()
  }, [path, size])
  if (error) return <p role="alert" className="destructive">{error}</p>
  if (!cues) return <LoadingLines label="Memuat subtitle…" count={5} className="rounded-md border p-4" />
  const filtered = cues.filter(cue => `${cue.number} ${cue.start} ${cue.end} ${cue.text}`.toLocaleLowerCase().includes(search.toLocaleLowerCase()))
  return <div className="subtitle-viewer">
    <div className="subtitle-viewer-toolbar"><Input aria-label="Cari subtitle" placeholder="Cari subtitle…" value={search} onChange={event => setSearch(event.target.value)} /><span role="status">{filtered.length} / {cues.length} cue</span></div>
    <div className="subtitle-viewer-scroll" tabIndex={0} aria-label="Isi subtitle">
      <table><thead><tr><th scope="col">#</th><th scope="col">Timestamp</th><th scope="col">Teks</th></tr></thead><tbody>{filtered.map((cue, index) => <tr key={index}><td>{cue.number}</td><td><time>{cue.start}</time><span className="subtitle-time-separator"> → </span><time>{cue.end}</time></td><td>{cue.text}</td></tr>)}</tbody></table>
      {!filtered.length && <p>Tidak ada hasil.</p>}
    </div>
  </div>
}
