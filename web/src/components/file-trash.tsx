import { useEffect, useState } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { File01Icon, FolderOpenIcon } from '@hugeicons/core-free-icons'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

type TrashEntry = { id: string; path: string; directory: boolean; expiresAt: string }
const expiryFormat = new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' })
const basename = (path: string) => path.slice(path.lastIndexOf('/') + 1)

export function FileTrash({ busy, setBusy, onRestore }: { busy: boolean; setBusy: (busy: boolean) => void; onRestore: () => void }) {
  const [items, setItems] = useState<TrashEntry[] | null>(null)
  const [reload, setReload] = useState(0)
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
      onRestore()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Item gagal dipulihkan.')
    } finally {
      setBusy(false)
    }
  }

  return <>
    {error && <p role="alert" className="destructive">{error}</p>}
    {notice && <p role="status" className="text-sm">{notice}</p>}
    {items === null ? error
      ? <Button type="button" variant="outline" size="sm" onClick={() => { setError(''); setReload(value => value + 1) }}>Coba lagi</Button>
      : <p role="status" className="text-sm text-muted-foreground">Memuat Trash…</p>
      : items.length === 0 ? <p className="text-sm text-muted-foreground">Trash kosong.</p>
      : <ul className="divide-y border-y">
        {items.map(item => <li key={item.id} className="py-2.5">
          <div className="flex items-center gap-3">
            <HugeiconsIcon icon={item.directory ? FolderOpenIcon : File01Icon} size={18} className="shrink-0 text-muted-foreground" aria-hidden="true" />
            <div className="min-w-0 flex-1 text-sm wrap-anywhere">
              <p className="font-medium">{basename(item.path)}</p>
              <p className="text-xs text-muted-foreground">Downloads/{item.path}</p>
              <p className="text-xs text-muted-foreground">Hapus permanen <time dateTime={item.expiresAt}>{expiryFormat.format(new Date(item.expiresAt))}</time></p>
            </div>
            <Button type="button" variant="outline" size="sm" disabled={busy || renameID === item.id} onClick={() => void restore(item)} aria-label={`Pulihkan ${basename(item.path)}`}>Pulihkan</Button>
          </div>
          {renameID === item.id && <form className="mt-2" onSubmit={event => { event.preventDefault(); if (name.trim()) void restore(item, name) }}>
            <label htmlFor="restore-name" className="text-sm">Nama baru di folder asal</label>
            <Input id="restore-name" value={name} disabled={busy} onChange={event => setName(event.target.value)} required autoFocus />
            <div className="flex justify-end gap-2">
              <Button type="button" variant="ghost" size="sm" disabled={busy} onClick={() => { setRenameID(''); setError('') }}>Batal</Button>
              <Button type="submit" size="sm" disabled={busy || !name.trim()}>Pulihkan dengan nama baru</Button>
            </div>
          </form>}
        </li>)}
      </ul>}
  </>
}
