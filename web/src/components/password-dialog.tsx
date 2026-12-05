import { useState } from 'react'
import { Dialog } from 'radix-ui'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

export function PasswordDialog({ open, onClose, onCloseAutoFocus }: {
  open: boolean
  onClose: () => void
  onCloseAutoFocus: (event: Event) => void
}) {
  const [password, setPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  function close() {
    if (busy) return
    onClose(); setPassword(''); setNewPassword(''); setError('')
  }
  async function submit() {
    setBusy(true); setError('')
    try {
      const response = await fetch('/api/auth/password', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ password, newPassword }) })
      if (!response.ok) throw new Error((await response.text()).trim() || 'Ganti password gagal.')
      onClose(); setPassword(''); setNewPassword('')
    } catch (e) { setError(e instanceof Error ? e.message : 'Ganti password gagal.') }
    finally { setBusy(false) }
  }
  return <Dialog.Root open={open} onOpenChange={value => { if (!value) close() }}>
    <Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className="file-dialog" onCloseAutoFocus={onCloseAutoFocus}>
      <Dialog.Title>Ganti password</Dialog.Title><Dialog.Description>Sesi di perangkat lain akan keluar.</Dialog.Description>
      <form onSubmit={event => { event.preventDefault(); void submit() }}>
        <label htmlFor="password-current">Password lama</label><Input id="password-current" type="password" autoComplete="current-password" required maxLength={1024} value={password} disabled={busy} onChange={event => setPassword(event.target.value)} />
        <label htmlFor="password-new">Password baru</label><Input id="password-new" type="password" autoComplete="new-password" required maxLength={1024} value={newPassword} disabled={busy} onChange={event => setNewPassword(event.target.value)} />
        {error && <p role="alert" className="destructive">{error}</p>}
        <div className="file-dialog-actions"><Button type="button" variant="outline" disabled={busy} onClick={close}>Batal</Button><Button type="submit" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan'}</Button></div>
      </form>
    </Dialog.Content></Dialog.Portal>
  </Dialog.Root>
}
