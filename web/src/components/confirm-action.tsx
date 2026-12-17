import { useRef, useState } from 'react'
import type { ReactElement, ReactNode, RefObject } from 'react'
import { Dialog } from 'radix-ui'
import { HugeiconsIcon } from '@hugeicons/react'
import { Cancel01Icon } from '@hugeicons/core-free-icons'
import { Button } from '@/components/ui/button'

export type Confirmation = { title: string; description: string; confirmLabel: string; confirmVariant?: 'default' | 'destructive'; focusConfirm?: boolean; onConfirm: () => void | Promise<void> }

export function ConfirmAction({ children, ...confirmation }: Confirmation & { children: ReactElement }) {
  const [pending, setPending] = useState<Confirmation | null>(null)
  return <ConfirmDialog pending={pending} onOpenChange={open => setPending(open ? confirmation : null)}>{children}</ConfirmDialog>
}

export function ConfirmDialog({ pending, onOpenChange, children, returnFocus, details, confirmDisabled }: {
  pending: Confirmation | null
  onOpenChange: (open: boolean) => void
  children?: ReactElement
  returnFocus?: RefObject<HTMLElement | null>
  details?: ReactNode
  confirmDisabled?: boolean
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const cancel = useRef<HTMLButtonElement>(null)
  const confirm = useRef<HTMLButtonElement>(null)
  return <Dialog.Root open={pending !== null} onOpenChange={open => { if (!busy) { onOpenChange(open); setError('') } }}>
    {children && <Dialog.Trigger asChild>{children}</Dialog.Trigger>}
    <Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content role="alertdialog" aria-modal="true" className="file-dialog confirmation-dialog"
      onOpenAutoFocus={event => { event.preventDefault(); (pending?.focusConfirm ? confirm.current : cancel.current)?.focus() }}
      onCloseAutoFocus={event => { if (returnFocus?.current) { event.preventDefault(); returnFocus.current.focus() } }}
      onEscapeKeyDown={event => { if (busy) event.preventDefault() }}
      onPointerDownOutside={event => { if (busy) event.preventDefault() }}>
      <Dialog.Title>{pending?.title}</Dialog.Title><Dialog.Description className="confirmation-description">{pending?.description}</Dialog.Description>
      {details}
      {error && <p role="alert" className="destructive">{error}</p>}
      <div className="file-dialog-actions" onKeyDown={event => {
        if (busy || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
        if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
        event.preventDefault()
        const target = event.key === 'ArrowLeft' ? cancel.current : confirm.current
        target?.focus()
      }}><Dialog.Close asChild><Button ref={cancel} type="button" variant="outline" disabled={busy}>Batal</Button></Dialog.Close><Button ref={confirm} type="button" variant={pending?.confirmVariant ?? 'destructive'} disabled={busy || confirmDisabled} onClick={async () => {
        if (!pending || busy || confirmDisabled) return
        setBusy(true); setError('')
        try { await pending.onConfirm(); onOpenChange(false) }
        catch (e) { setError(e instanceof Error ? e.message : 'Operasi gagal.') }
        finally { setBusy(false) }
      }}>{busy ? 'Memproses…' : pending?.confirmLabel}</Button></div>
      <Dialog.Close asChild><button type="button" className="file-dialog-close" aria-label="Tutup dialog" disabled={busy}><HugeiconsIcon icon={Cancel01Icon} size={18} aria-hidden="true" /></button></Dialog.Close>
    </Dialog.Content></Dialog.Portal>
  </Dialog.Root>
}
