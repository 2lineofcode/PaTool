import { useEffect, useState } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { Delete02Icon } from '@hugeicons/core-free-icons'
import { Button } from '@/components/ui/button'
import { ConfirmDialog } from '@/components/confirm-action'
import { downloadBytes, fileTotalSize } from '@/lib/downloads'

type Plan = { files: { path: string; size: number }[]; folders: number; bytes: number; token: string }
type Result = { completed: string[]; failed: Record<string, string> }

export function FileCleanup({ total, disabled, onResult }: { total: string; disabled: boolean; onResult: (result: Result) => void }) {
  const [open, setOpen] = useState(false)
  const [plan, setPlan] = useState<Plan>()
  const [error, setError] = useState('')

  useEffect(() => {
    if (!open) return
    const controller = new AbortController()
    fetch('/api/files/cleanup', { signal: controller.signal, cache: 'no-store' })
      .then(async response => {
        if (!response.ok) throw new Error((await response.text()).trim())
        return await response.json() as Plan
      })
      .then(value => { if (!controller.signal.aborted) setPlan(value) })
      .catch(failure => { if (!controller.signal.aborted) setError(failure instanceof Error ? failure.message : 'Cleanup gagal dimuat.') })
    return () => controller.abort()
  }, [open])

  return <ConfirmDialog
    pending={open ? {
      title: 'Cleanup Complete Job',
      description: 'Video asli dan versi sementara dalam daftar ini akan dipindahkan ke Trash selama 72 jam. Video Complete dan subtitle tetap di folder masing-masing.',
      confirmLabel: 'Pindahkan ke Trash',
      onConfirm: async () => {
        if (!plan?.files.length) return
        const response = await fetch(`/api/files/cleanup?${new URLSearchParams({ token: plan.token })}`, { method: 'POST' })
        if (!response.ok) throw new Error((await response.text()).trim())
        onResult(await response.json() as Result)
      },
    } : null}
    onOpenChange={value => { setOpen(value); setPlan(undefined); setError('') }}
    confirmDisabled={!plan?.files.length}
    details={error ? <p role="alert" className="destructive">{error}</p> : !plan ? <p role="status">Memindai folder Downloads…</p> : !plan.files.length ? <p role="status">Tidak ada video yang perlu dibersihkan.</p> : <div className="grid min-w-0 gap-2 text-sm">
      <p className="font-medium">{plan.files.length} video di {plan.folders} folder <strong className="font-bold tabular-nums">{fileTotalSize(plan.bytes)}</strong></p>
      <ul className="max-h-60 overflow-auto rounded-md border p-2" aria-label="Video yang akan dipindahkan ke Trash">
        {plan.files.map(file => <li className="flex min-w-0 justify-between gap-3 px-1 py-1" key={file.path}>
          <span className="truncate" title={file.path}>{file.path}</span><span className="shrink-0 text-muted-foreground tabular-nums">{downloadBytes(file.size)}</span>
        </li>)}
      </ul>
    </div>}
  ><Button variant="outline" disabled={disabled}><HugeiconsIcon icon={Delete02Icon} size={16} aria-hidden="true" />Cleanup Complete Job <strong className="font-bold tabular-nums">{total}</strong></Button></ConfirmDialog>
}
