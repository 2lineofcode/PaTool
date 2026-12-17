import { LoadingLines } from '@/components/ui/skeleton'
import { useEffect, useState } from 'react'
import { Dialog } from 'radix-ui'
import { HugeiconsIcon } from '@hugeicons/react'
import { ArrowRight01Icon, File01Icon, FolderOpenIcon, Search01Icon } from '@hugeicons/core-free-icons'
import { ConfirmAction } from '@/components/confirm-action'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { trashFolderContents } from '@/lib/file-selection'

type TrashEntry = { id: string; path: string; directory: boolean; expiresAt: string }
const expiryFormat = new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' })
const basename = (path: string) => path.slice(path.lastIndexOf('/') + 1)

export function FileTrash({ busy, setBusy, onChange }: { busy: boolean; setBusy: (busy: boolean) => void; onChange: () => void }) {
  const [items, setItems] = useState<TrashEntry[] | null>(null)
  const [reload, setReload] = useState(0)
  const [folder, setFolder] = useState('')
  const [search, setSearch] = useState('')
  const [renameID, setRenameID] = useState('')
  const [name, setName] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  useEffect(() => {
    const controller = new AbortController()
    fetch('/api/files/trash', { signal: controller.signal, cache: 'no-store' })
      .then(async response => {
        if (!response.ok) throw new Error('Trash tidak bisa dimuat.')
        return response.json() as Promise<TrashEntry[]>
      })
      .then(entries => { if (!controller.signal.aborted) setItems(entries) })
      .catch(() => { if (!controller.signal.aborted) setError('Trash tidak bisa dimuat.') })
    return () => controller.abort()
  }, [reload])

  async function restore(item: TrashEntry, newName?: string) {
    if (busy) return
    setBusy(true)
    setError('')
    setNotice('')
    try {
      const response = await fetch(`/api/files/trash/${encodeURIComponent(item.id)}/restore`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: newName }),
      })
      if (response.status === 409) {
        setRenameID(item.id)
        setName(newName ?? basename(item.path))
      }
      if (response.status === 404) {
        setItems(current => current?.filter(entry => entry.id !== item.id) ?? null)
        setRenameID('')
      }
      if (!response.ok) throw new Error((await response.text()).trim() || 'Item gagal dipulihkan.')
      setItems(current => current?.filter(entry => entry.id !== item.id) ?? null)
      setRenameID('')
      setNotice(`${newName ?? basename(item.path)} dipulihkan.`)
      onChange()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Item gagal dipulihkan.')
    } finally {
      setBusy(false)
    }
  }

  async function emptyTrash() {
    if (busy) return
    setBusy(true)
    setError('')
    setNotice('')
    try {
      const response = await fetch('/api/files/trash', { method: 'DELETE' })
      if (!response.ok) throw new Error((await response.text()).trim() || 'Trash gagal dikosongkan.')
      setItems([])
      openFolder('')
    } finally {
      setReload(value => value + 1)
      onChange()
      setBusy(false)
    }
  }

  async function restoreAll() {
    if (busy) return
    setBusy(true)
    setError('')
    setNotice('')
    try {
      const response = await fetch('/api/files/trash/restore-all', { method: 'POST' })
      if (!response.ok) throw new Error((await response.text()).trim() || 'Trash gagal dipulihkan.')
      const result = await response.json() as { completed: string[]; failed: Record<string, string> }
      const restored = new Set(result.completed)
      const failures = Object.values(result.failed)
      setItems(current => current?.filter(entry => !restored.has(entry.id)) ?? null)
      openFolder('')
      setNotice(`${restored.size} item dipulihkan ke folder asal.`)
      if (failures.length) setError(`${failures.length} item gagal dipulihkan. ${failures[0]}`)
    } finally {
      setReload(value => value + 1)
      onChange()
      setBusy(false)
    }
  }

  const searching = search.trim() !== ''
  const parts = folder ? folder.split('/') : []
  const { folders, entries } = trashFolderContents(items ?? [], folder, search)

  function resetRestoreForm() {
    setRenameID('')
    setError('')
  }

  function openFolder(path: string) {
    setFolder(path)
    setSearch('')
    resetRestoreForm()
  }

  return <>
    {error && <p role="alert" className="destructive">{error}</p>}
    {notice && <p role="status" className="text-sm">{notice}</p>}
    {items === null ? error
      ? <Button type="button" variant="outline" size="sm" onClick={() => { setError(''); setReload(value => value + 1) }}>Coba lagi</Button>
      : <LoadingLines label="Memuat Trash…" className="gap-6 border-y p-3" />
      : <>
      <div className="trash-toolbar mb-3 flex items-center justify-between gap-4">
        <nav aria-label="Folder asal di Trash" className="file-breadcrumb">
          <button type="button" disabled={busy} aria-current={!folder && !searching ? 'location' : undefined} onClick={() => openFolder('')}>Downloads</button>
          {!searching && parts.map((part, index) => <span key={index}>
            <span aria-hidden="true">/</span>
            <button type="button" disabled={busy} aria-current={index === parts.length - 1 ? 'location' : undefined} onClick={() => openFolder(parts.slice(0, index + 1).join('/'))}>{part}</button>
          </span>)}
        </nav>
        <div className="file-search shrink-0">
          <HugeiconsIcon icon={Search01Icon} size={18} aria-hidden="true" />
          <Input type="search" aria-label="Cari di seluruh Trash" placeholder="Cari di Trash…" value={search} disabled={busy} onChange={event => { setSearch(event.target.value); resetRestoreForm() }} />
        </div>
      </div>
      {folders.length === 0 && entries.length === 0
        ? <p role="status" className="text-sm text-muted-foreground">{items.length === 0 ? 'Trash kosong.' : searching ? 'Tidak ada hasil pencarian.' : 'Folder ini kosong.'}</p>
        : <ul key={searching ? search : folder} className="max-h-[min(50svh,460px)] divide-y overflow-y-auto border-y">
        {folders.map(group => <li key={group.path}>
          <Button type="button" variant="ghost" disabled={busy} className="w-full justify-start gap-3 px-2" onClick={() => openFolder(group.path)}>
            <HugeiconsIcon icon={FolderOpenIcon} size={18} className="shrink-0 text-muted-foreground" aria-hidden="true" />
            <span className="min-w-0 flex-1 truncate text-left" title={group.name}>{group.name}</span>
            <span className="text-xs text-muted-foreground">{group.count} item</span>
            <HugeiconsIcon icon={ArrowRight01Icon} size={16} aria-hidden="true" />
          </Button>
        </li>)}
        {entries.map(item => <li key={item.id} className="px-2 py-2">
          <div className="trash-file flex items-center gap-3">
            <HugeiconsIcon icon={item.directory ? FolderOpenIcon : File01Icon} size={18} className="shrink-0 text-muted-foreground" aria-hidden="true" />
            <div className="min-w-0 flex-1 text-sm wrap-anywhere">
              <p className="font-medium">{basename(item.path)}</p>
              {searching && <p className="text-xs text-muted-foreground">Downloads/{item.path}</p>}
              {item.directory && <p className="text-xs text-muted-foreground">Folder di Trash</p>}
            </div>
            <time className="w-44 shrink-0 text-xs text-muted-foreground" dateTime={item.expiresAt}>Hapus <span className="whitespace-nowrap">{expiryFormat.format(new Date(item.expiresAt))}</span></time>
            <Button type="button" variant="outline" size="sm" disabled={busy || renameID === item.id} onClick={() => void restore(item)} aria-label={`Pulihkan ${basename(item.path)}`}>Pulihkan</Button>
          </div>
          {renameID === item.id && <form className="mt-2" onSubmit={event => { event.preventDefault(); if (name.trim()) void restore(item, name) }}>
            <label htmlFor="restore-name" className="text-sm">Nama baru di folder asal</label>
            <Input id="restore-name" value={name} disabled={busy} onChange={event => setName(event.target.value)} required autoFocus />
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" size="sm" disabled={busy} onClick={resetRestoreForm}>Batal</Button>
              <Button type="submit" size="sm" disabled={busy || !name.trim()}>Pulihkan dengan nama baru</Button>
            </div>
          </form>}
        </li>)}
      </ul>}
      </>}
    <div className="file-dialog-actions">
      <div className="mr-auto flex gap-2">
        <ConfirmAction title="Kosongkan Trash?"
          description="Semua item di Trash akan dihapus permanen, termasuk item di luar folder atau hasil pencarian ini. Item yang dihapus tidak bisa dipulihkan."
          confirmLabel="Delete all forever" onConfirm={emptyTrash}>
          <Button type="button" variant="destructive" disabled={busy || !items?.length}>Delete all forever</Button>
        </ConfirmAction>
        <ConfirmAction title="Pulihkan semua item?"
          description="Semua item di Trash akan dipulihkan ke folder asal, termasuk item di luar folder atau hasil pencarian ini. Item dengan nama yang bentrok tetap di Trash."
          confirmLabel="Restore All" confirmVariant="default" onConfirm={restoreAll}>
          <Button type="button" variant="outline" disabled={busy || !items?.length}>Restore All</Button>
        </ConfirmAction>
      </div>
      <Dialog.Close asChild><Button type="button" variant="outline" disabled={busy}>Tutup</Button></Dialog.Close>
    </div>
  </>
}
