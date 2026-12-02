import { useEffect, useRef, useState } from 'react'
import { ArrowDown01Icon, ArrowUp01Icon, Cancel01Icon, Upload04Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { Button } from '@/components/ui/button'
import { ConfirmAction } from '@/components/confirm-action'
import { downloadBytes } from '@/lib/downloads'
import { mediaDuration } from '@/lib/media-metadata'

type Upload = { id: number; name: string; folder: string; status: 'queued' | 'uploading' | 'done' | 'cancelled' | 'failed'; percent: number; bytesPerSecond?: number; remainingSeconds?: number; error?: string }
type Pending = { id: number; folder: string; file: File }
type UploadResult = { completed: string[]; failed: Record<string, string> }

export function useUploadQueue() {
  const [jobs, setJobs] = useState<Upload[]>([])
  const [collapsed, setCollapsed] = useState(false)
  const [revision, setRevision] = useState(0)
  const pending = useRef<Pending[]>([])
  const failed = useRef(new Map<number, Pending>())
  const active = useRef<{ id: number; request: XMLHttpRequest; saving: boolean } | null>(null)
  const nextID = useRef(0)
  const hasPendingUploads = jobs.some(job => job.status === 'queued' || job.status === 'uploading')

  useEffect(() => {
    if (!hasPendingUploads) return
    function warnBeforeLeaving(event: BeforeUnloadEvent) {
      event.preventDefault()
      event.returnValue = true
    }
    window.addEventListener('beforeunload', warnBeforeLeaving)
    return () => window.removeEventListener('beforeunload', warnBeforeLeaving)
  }, [hasPendingUploads])

  useEffect(() => () => {
    pending.current = []
    const request = active.current?.request
    active.current = null
    request?.abort()
  }, [])

  function update(id: number, fields: Partial<Upload>) {
    setJobs(current => current.map(job => job.id === id ? { ...job, ...fields } : job))
  }

  function startNext() {
    if (active.current) return
    const item = pending.current.shift()
    if (!item) return
    const { id, file, folder } = item
    const request = new XMLHttpRequest()
    const current = { id, request, saving: false }
    active.current = current
    update(id, { status: 'uploading' })

    function finish(status: 'done' | 'cancelled' | 'failed', error?: string) {
      if (active.current !== current) return
      active.current = null
      if (status === 'failed') failed.current.set(id, { id, file, folder })
      update(id, { status, error })
      if (status === 'done') setRevision(value => value + 1)
      startNext()
    }

    const startedAt = performance.now()
    request.upload.onprogress = event => {
      if (!event.lengthComputable || event.total <= 0) return
      const elapsed = (performance.now() - startedAt) / 1000
      const bytesPerSecond = elapsed >= 0.25 ? event.loaded / elapsed : 0
      update(id, {
        percent: Math.min(99, Math.floor(event.loaded / event.total * 100)),
        bytesPerSecond,
        remainingSeconds: bytesPerSecond > 0 ? Math.ceil((event.total - event.loaded) / bytesPerSecond) : undefined,
      })
    }
    request.upload.onload = () => {
      current.saving = true
      update(id, { percent: 100 })
    }
    request.onload = () => {
      if (request.status !== 200) { finish('failed', request.responseText.trim() || `Upload gagal (${request.status}).`); return }
      try {
        const result: UploadResult = JSON.parse(request.responseText)
        if (result.completed.length) finish('done')
        else finish('failed', Object.values(result.failed)[0] || 'Upload gagal.')
      } catch { finish('failed', 'Respons upload tidak valid.') }
    }
    request.onerror = () => finish('failed', 'Koneksi upload terputus.')
    request.onabort = () => finish('cancelled')
    try {
      request.open('POST', `/api/files/upload?${new URLSearchParams({ path: folder || '.' })}`)
      const body = new FormData()
      body.append('files', file, file.name)
      request.send(body)
    } catch { finish('failed', 'Upload gagal dimulai.') }
  }

  function enqueue(files: File[], folder: string) {
    if (!files.length) return
    const items = files.map(file => ({ id: ++nextID.current, file, folder }))
    pending.current.push(...items)
    setJobs(current => [...current, ...items.map(({ id, file }) => ({ id, folder, name: file.name, status: 'queued' as const, percent: 0 }))])
    setCollapsed(false)
    startNext()
  }

  function cancel(ids: number[]) {
    const cancelled = new Set(ids)
    pending.current = pending.current.filter(item => !cancelled.has(item.id))
    setJobs(current => current.map(job => job.status === 'queued' && cancelled.has(job.id) ? { ...job, status: 'cancelled' } : job))
    const item = active.current
    if (item && cancelled.has(item.id) && !item.saving) item.request.abort()
  }

  function retry(id: number) {
    const item = failed.current.get(id)
    if (!item) return
    failed.current.delete(id)
    pending.current.push(item)
    update(id, { status: 'queued', percent: 0, bytesPerSecond: undefined, remainingSeconds: undefined, error: undefined })
    startNext()
  }

  function clear() {
    failed.current.clear()
    setJobs([])
  }

  return { jobs, enqueue, cancel, retry, collapsed, setCollapsed, revision, clear }
}

export function UploadQueue({ jobs, cancel, retry, collapsed, setCollapsed, clear }: ReturnType<typeof useUploadQueue>) {
  if (!jobs.length) return null
  const queued = jobs.filter(job => job.status === 'queued')
  const uploading = jobs.find(job => job.status === 'uploading')
  const done = jobs.filter(job => job.status === 'done').length
  const cancellable = [...queued, ...(uploading && uploading.percent < 100 ? [uploading] : [])]
  const summary = uploading ? (uploading.percent === 100 ? 'Menyimpan…' : `Mengunggah ${uploading.percent}%`) : `${done} dari ${jobs.length} selesai`

  return <aside className="upload-queue" aria-label="Antrean upload">
    <header>
      <HugeiconsIcon icon={Upload04Icon} size={20} aria-hidden="true" />
      <div><strong>Upload</strong><p>{summary}{queued.length > 0 ? ` · ${queued.length} antre` : ''}</p>
        {uploading && uploading.percent < 100 && !!uploading.bytesPerSecond && <p>{downloadBytes(uploading.bytesPerSecond)}/s{uploading.remainingSeconds ? ` · ~${mediaDuration(uploading.remainingSeconds)} tersisa` : ''}</p>}
      </div>
      <Button type="button" variant="ghost" size="icon-sm" aria-label={collapsed ? 'Perluas antrean' : 'Ciutkan antrean'} aria-expanded={!collapsed} onClick={() => setCollapsed(!collapsed)}><HugeiconsIcon icon={collapsed ? ArrowUp01Icon : ArrowDown01Icon} size={17} /></Button>
      {!uploading && !queued.length && <Button type="button" variant="ghost" size="icon-sm" aria-label="Tutup antrean upload" onClick={clear}><HugeiconsIcon icon={Cancel01Icon} size={17} /></Button>}
    </header>
    {!collapsed && <>
      <ul className="upload-queue-items">{jobs.map(job => <li key={job.id}>
        <div className="upload-queue-file"><strong title={job.name}>{job.name}</strong><span title={job.folder}>Downloads{job.folder ? `/${job.folder}` : ''}</span></div>
        <span className="upload-queue-state">{job.status === 'queued' ? 'Antre' : job.status === 'done' ? 'Selesai' : job.status === 'cancelled' ? 'Dibatalkan' : job.status === 'failed' ? 'Gagal' : job.percent === 100 ? 'Menyimpan…' : `${job.percent}%`}</span>
        {job.status === 'queued' && <Button type="button" variant="ghost" size="icon-sm" aria-label={`Batalkan ${job.name}`} onClick={() => cancel([job.id])}><HugeiconsIcon icon={Cancel01Icon} size={16} /></Button>}
        {job.status === 'uploading' && job.percent < 100 && <ConfirmAction title="Batalkan upload?" description={`Upload ${job.name} akan dihentikan. File berikutnya tetap masuk antrean.`} confirmLabel="Batalkan upload" onConfirm={() => cancel([job.id])}><Button type="button" variant="ghost" size="icon-sm" aria-label={`Batalkan ${job.name}`}><HugeiconsIcon icon={Cancel01Icon} size={16} /></Button></ConfirmAction>}
        {job.status === 'uploading' && <progress max={100} value={job.percent} aria-label={`Progres ${job.name}`} />}
        {job.error && <p className="destructive" role="alert">{job.error}</p>}
        {job.status === 'failed' && <div className="col-span-full"><Button type="button" variant="outline" size="sm" onClick={() => retry(job.id)}>Coba lagi</Button></div>}
      </li>)}</ul>
      {cancellable.length > 1 && <footer><ConfirmAction title="Batalkan antrean upload?" description="Upload yang sedang dikirim dan file yang masih antre akan dibatalkan. File yang sudah disimpan tetap ada." confirmLabel="Batalkan antrean" onConfirm={() => cancel(cancellable.map(job => job.id))}><Button type="button" variant="ghost" size="sm">Batalkan antrean</Button></ConfirmAction></footer>}
    </>}
  </aside>
}
