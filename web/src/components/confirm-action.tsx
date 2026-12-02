import { useState } from 'react'
import type { ReactElement } from 'react'
import { AlertDialog } from 'radix-ui'
import { Button } from '@/components/ui/button'

type Confirmation = { title: string; description: string; confirmLabel: string; onConfirm: () => void | Promise<void> }
export function ConfirmAction({ children, ...confirmation }: Confirmation & { children: ReactElement }) {
  const [pending, setPending] = useState<Confirmation | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  return <AlertDialog.Root open={pending !== null} onOpenChange={open => { if (!busy) { setPending(open ? confirmation : null); setError('') } }}>
    <AlertDialog.Trigger asChild>{children}</AlertDialog.Trigger>
    <AlertDialog.Portal><AlertDialog.Overlay className="file-dialog-overlay" /><AlertDialog.Content className="file-dialog" onEscapeKeyDown={event => { if (busy) event.preventDefault() }}>
      <AlertDialog.Title>{pending?.title}</AlertDialog.Title><AlertDialog.Description className="confirmation-description">{pending?.description}</AlertDialog.Description>
      {error && <p role="alert" className="destructive">{error}</p>}
      <div className="file-dialog-actions"><AlertDialog.Cancel asChild><Button type="button" variant="outline" disabled={busy}>Batal</Button></AlertDialog.Cancel><Button type="button" variant="destructive" disabled={busy} onClick={async () => {
        if (!pending || busy) return
        setBusy(true); setError('')
        try { await pending.onConfirm(); setPending(null) }
        catch (e) { setError(e instanceof Error ? e.message : 'Operasi gagal.') }
        finally { setBusy(false) }
      }}>{busy ? 'Memproses…' : pending?.confirmLabel}</Button></div>
    </AlertDialog.Content></AlertDialog.Portal>
  </AlertDialog.Root>
}
