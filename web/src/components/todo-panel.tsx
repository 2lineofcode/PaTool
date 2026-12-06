import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { useEffect, useState } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { ArrowDown01Icon, Delete02Icon, Edit02Icon, PlusSignIcon } from '@hugeicons/core-free-icons'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { groupTodos, type Todo } from '@/lib/todo'

function PriorityPicker({ value, label, disabled, compact = false, onChange }: { value: number; label: string; disabled: boolean; compact?: boolean; onChange: (value: number) => void }) {
  return <DropdownMenu>
    <DropdownMenuTrigger asChild>
      <Button type="button" variant={compact ? 'ghost' : 'outline'} size={compact ? 'xs' : 'default'} disabled={disabled}
        aria-label={`${label}, P${value}`} className={`gap-1 tabular-nums ${compact ? 'bg-muted/60 text-muted-foreground hover:text-foreground' : 'px-2'}`}>
        P{value}<HugeiconsIcon icon={ArrowDown01Icon} className="size-3 text-muted-foreground" aria-hidden="true" />
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end" className="z-[82] min-w-20">
      <DropdownMenuRadioGroup value={String(value)} onValueChange={next => { if (Number(next) !== value) onChange(Number(next)) }}>
        {[0, 1, 2, 3, 4, 5].map(priority => <DropdownMenuRadioItem key={priority} value={String(priority)}>P{priority}</DropdownMenuRadioItem>)}
      </DropdownMenuRadioGroup>
    </DropdownMenuContent>
  </DropdownMenu>
}

async function todoRequest(path: string, options: RequestInit = {}) {
  const response = await fetch(`/api/todos${path}`, { cache: 'no-store', ...options })
  if (!response.ok) throw new Error((await response.text()).trim() || 'Permintaan TODO gagal.')
  return response
}

export function TodoPanel({ busy, setBusy }: { busy: boolean; setBusy: (next: boolean) => void }) {
  const [items, setItems] = useState<Todo[] | null>(null)
  const [draft, setDraft] = useState('')
  const [draftPriority, setDraftPriority] = useState(3)
  const [editing, setEditing] = useState<Todo | null>(null)
  const [error, setError] = useState('')
  const [reload, setReload] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    todoRequest('', { signal: controller.signal })
      .then(response => response.json() as Promise<Todo[]>)
      .then(data => { if (!controller.signal.aborted) setItems(data) })
      .catch(e => { if (!controller.signal.aborted) setError(e.message) })
    return () => controller.abort()
  }, [reload])

  async function save(fields: Partial<Pick<Todo, 'title' | 'completed' | 'priority'>>, id?: number) {
    if (busy) return
    setBusy(true)
    setError('')
    try {
      const response = await todoRequest(id === undefined ? '' : `/${id}`, {
        method: id === undefined ? 'POST' : 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(fields),
      })
      const item: Todo = await response.json()
      setItems(current => id === undefined ? [item, ...(current ?? [])] : (current ?? []).map(todo => todo.id === id ? item : todo))
      if (id === undefined) {
        setDraft('')
        setDraftPriority(3)
      }
      if (fields.title !== undefined && id !== undefined) setEditing(null)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Perubahan TODO gagal disimpan.')
    } finally {
      setBusy(false)
    }
  }

  async function remove(id: number) {
    setBusy(true)
    setError('')
    try {
      await todoRequest(`/${id}`, { method: 'DELETE' })
      setItems(current => current?.filter(todo => todo.id !== id) ?? [])
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Tugas gagal dihapus.')
    } finally {
      setBusy(false)
    }
  }

  const groups = groupTodos(items ?? [])

  return <>
    <form className="todo-editor flex gap-2" onSubmit={event => { event.preventDefault(); if (items !== null && !busy && draft.trim()) void save({ title: draft.trim(), priority: draftPriority }) }}>
      <Input aria-label="Tugas baru" placeholder="Tugas baru…" value={draft} maxLength={200} onChange={event => setDraft(event.target.value)} readOnly={busy} />
      <PriorityPicker label="Prioritas tugas baru" value={draftPriority} disabled={busy} onChange={setDraftPriority} />
      <Button type="submit" disabled={busy || !items || !draft.trim()}><HugeiconsIcon icon={PlusSignIcon} aria-hidden="true" />Tambah</Button>
    </form>
    {error && <p role="alert" className="text-sm text-destructive">{error}</p>}
    {items === null ? error
      ? <Button className="self-start" variant="outline" size="sm" onClick={() => { setError(''); setReload(value => value + 1) }}>Coba lagi</Button>
      : <LoadingSkeleton label="Memuat TODO…" className="grid gap-4">
        <Skeleton className="h-3 w-24" />
        {[1, 2, 3].map(row => <div className="flex items-center gap-3" key={row}>
          <Skeleton className="size-4" /><Skeleton className="h-3 w-2/3" />
        </div>)}
      </LoadingSkeleton>
      : groups.length === 0 ? <p className="text-sm text-muted-foreground">Belum ada tugas.</p>
      : <div className="min-h-0 space-y-4 overflow-y-auto" aria-label="Daftar tugas" role="region">
        {groups.map(group => <section key={`${group.priority}-${group.date}`}>
          <h3 className="flex items-center gap-2 border-b px-1 pb-2 text-xs text-muted-foreground">
            <span className={`rounded-md px-1.5 py-0.5 font-semibold ${group.priority === 0 ? 'bg-destructive/10 text-destructive' : 'bg-muted text-foreground'}`}>P{group.priority}</span>
            {group.date}
          </h3>
          <ul className="divide-y border-b">
            {group.items.map(item => <li key={item.id} className="flex min-h-11 items-center gap-2 px-1 py-1.5">
              {editing?.id === item.id ? <form className="todo-editor flex min-w-0 flex-1 items-center gap-2" onSubmit={event => { event.preventDefault(); if (editing.title.trim()) void save({ title: editing.title.trim() }, item.id) }}>
                <Input autoFocus aria-label="Edit judul tugas" maxLength={200} value={editing.title} readOnly={busy} onChange={event => setEditing({ ...editing, title: event.target.value })} />
                <Button type="submit" size="sm" disabled={busy || !editing.title.trim()}>Simpan</Button>
                <Button type="button" variant="ghost" size="sm" disabled={busy} onClick={() => setEditing(null)}>Batal</Button>
              </form> : <>
                <label className="flex min-w-0 flex-1 cursor-pointer items-center gap-3 text-sm">
                  <input type="checkbox" className="size-4 shrink-0 accent-foreground" checked={item.completed} disabled={busy} onChange={event => void save({ completed: event.target.checked }, item.id)} />
                  <span className={`min-w-0 wrap-anywhere ${item.completed ? 'text-muted-foreground line-through' : ''}`}>{item.title}</span>
                </label>
                <PriorityPicker compact label={`Prioritas ${item.title}`} value={item.priority} disabled={busy} onChange={priority => void save({ priority }, item.id)} />
                <Button variant="ghost" size="icon-sm" disabled={busy} aria-label={`Edit ${item.title}`} onClick={() => setEditing(item)}><HugeiconsIcon icon={Edit02Icon} aria-hidden="true" /></Button>
                <Button type="button" variant="ghost" size="icon-sm" disabled={busy} aria-label={`Hapus ${item.title}`} onClick={() => void remove(item.id)}><HugeiconsIcon icon={Delete02Icon} aria-hidden="true" /></Button>
              </>}
            </li>)}
          </ul>
        </section>)}
      </div>}
  </>
}
