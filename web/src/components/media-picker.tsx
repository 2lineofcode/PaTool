import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { useEffect, useState } from 'react'
import type { ReactElement, ReactNode } from 'react'
import { Dialog } from 'radix-ui'
import { HugeiconsIcon } from '@hugeicons/react'
import { FolderOpenIcon, File01Icon } from '@hugeicons/core-free-icons'
import { Button } from '@/components/ui/button'
import { MediaInfoDialog, MediaMetadata } from '@/components/media-metadata'
import { Input } from '@/components/ui/input'
import { isCompressVideo } from '@/lib/compression'
import { downloadBytes } from '@/lib/downloads'

type Entry = { name: string; directory: boolean; size: number }
const parent = (path: string) => path.split('/').slice(0, -1).join('/')
const join = (folder: string, name: string) => [folder, name].filter(Boolean).join('/')
export function MediaPicker({ id, value, disabled, label, accepts, onChoose, showVideoSummary = true, trigger, children }: {
  id?: string
  value: string
  disabled?: boolean
  label: string
  accepts: (name: string) => boolean
  onChoose: (path: string, size: number) => void
  showVideoSummary?: boolean
  trigger?: ReactElement
  children?: ReactNode
}) {
  const [open, setOpen] = useState(false)
  const [folder, setFolder] = useState('')
  const [entries, setEntries] = useState<Entry[]>([])
  const [query, setQuery] = useState('')
  const [selected, setSelected] = useState('')
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [reload, setReload] = useState(0)
  useEffect(() => {
    if (!open) return
    const controller = new AbortController()
    setLoading(true); setEntries([]); setError('')
    fetch(`/api/files?${new URLSearchParams({ path: folder || '.' })}`, { cache: 'no-store', signal: controller.signal })
      .then(async response => { if (!response.ok) throw new Error((await response.text()).trim() || 'Folder tidak tersedia.'); return response.json() as Promise<Entry[]> })
      .then(result => { if (!controller.signal.aborted) setEntries(result) })
      .catch(e => { if (!controller.signal.aborted) setError(e.message) })
      .finally(() => { if (!controller.signal.aborted) setLoading(false) })
    return () => controller.abort()
  }, [open, folder, reload])
  function toggle(next: boolean) {
    if (next) { setFolder(value ? parent(value) : new URLSearchParams(location.search).get('folder') || ''); setSelected(value); setQuery(''); setEntries([]); setError(''); setLoading(true) }
    setOpen(next)
  }
  function navigate(path: string) { if (path === folder) setReload(current => current + 1); setFolder(path); setSelected(''); setQuery(''); setEntries([]); setLoading(true) }
  function choose(entry: Entry) {
    const path = join(folder, entry.name)
    if (entry.directory) { navigate(path); return }
    onChoose(path, entry.size); setOpen(false)
  }
  const candidate = entries.find(entry => join(folder, entry.name) === selected && (entry.directory || accepts(entry.name)))
  const visible = entries.filter(entry => (entry.directory || accepts(entry.name)) && entry.name.toLocaleLowerCase().includes(query.toLocaleLowerCase())).sort((a, b) => Number(b.directory) - Number(a.directory) || a.name.localeCompare(b.name, undefined, { numeric: true }))
  return <Dialog.Root open={open} onOpenChange={toggle}>
    <div className="media-picker-field">
      <Dialog.Trigger asChild>{trigger ?? <Button id={id} type="button" variant="outline" className="media-picker-trigger" disabled={disabled} title={value || label}>
        <HugeiconsIcon icon={FolderOpenIcon} size={16} /><span>{value ? value.split('/').at(-1) : label}</span>
      </Button>}</Dialog.Trigger>
      {value && <MediaInfoDialog key={value} path={value} />}
    </div>
    {value && (showVideoSummary && isCompressVideo(value)
      ? <MediaMetadata key={value} path={value} summary />
      : <p className="compress-hint media-picker-path" title={`Downloads/${value}`}>Downloads/{value}</p>)}
    <Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className="file-dialog media-picker-dialog">
      <div><Dialog.Title>{label}</Dialog.Title><Dialog.Description className="compress-hint">Pilih item, lalu tekan Buka atau Pilih.</Dialog.Description>{children}</div>
      <div className="media-picker-location"><nav aria-label="Lokasi folder"><button type="button" onClick={() => navigate('')}>Downloads</button>{folder.split('/').filter(Boolean).map((name, index, parts) => <span key={index}> / <button type="button" onClick={() => navigate(parts.slice(0, index + 1).join('/'))}>{name}</button></span>)}</nav><Button type="button" variant="ghost" size="sm" disabled={!folder} onClick={() => navigate(parent(folder))}>Naik</Button></div>
      <Input aria-label="Cari file di folder" placeholder="Cari di folder ini…" value={query} onChange={event => setQuery(event.target.value)} />
      <div className="media-picker-list" aria-label="Daftar file" aria-busy={loading}>
        {loading ? <LoadingSkeleton label="Memuat file…">
          {[1, 2, 3, 4, 5].map(row => <div className="media-picker-row" key={row}>
            <Skeleton className="size-5" /><Skeleton className="h-3 w-1/2" /><Skeleton className="ml-auto h-3 w-12" />
          </div>)}
        </LoadingSkeleton> : error ? <div><p role="alert" className="destructive">{error}</p><Button type="button" variant="outline" onClick={() => setReload(current => current + 1)}>Coba lagi</Button></div> : visible.length ? visible.map(entry => <button type="button" className="media-picker-row" key={entry.name} aria-pressed={selected === join(folder, entry.name)} title={entry.name} onClick={() => setSelected(join(folder, entry.name))} onDoubleClick={() => choose(entry)} onKeyDown={event => { if (event.key === 'Enter') { event.preventDefault(); choose(entry) } }}><HugeiconsIcon icon={entry.directory ? FolderOpenIcon : File01Icon} size={19} /><span>{entry.name}</span><small>{entry.directory ? 'Folder' : downloadBytes(entry.size)}</small></button>) : <p>Tidak ada file yang sesuai.</p>}
      </div>
      <div className="media-picker-footer"><span title={candidate?.name}>{candidate?.name}</span><Button type="button" variant="outline" onClick={() => toggle(false)}>Batal</Button><Button type="button" disabled={loading || !!error || !candidate} onClick={() => { if (candidate) choose(candidate) }}>{candidate?.directory ? 'Buka' : 'Pilih'}</Button></div>
    </Dialog.Content></Dialog.Portal>
  </Dialog.Root>
}
