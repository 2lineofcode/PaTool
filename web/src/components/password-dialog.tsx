import { useState } from 'react'
import { Dialog } from 'radix-ui'
import { HugeiconsIcon } from '@hugeicons/react'
import { Key01Icon } from '@hugeicons/core-free-icons'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

export function PasswordDialog() {
  const [open, setOpen] = useState(false)
  const [password, setPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  function toggle(value: boolean) {
    if (busy) return
    setOpen(value); setPassword(''); setNewPassword(''); setError('')
  }
  async function submit() {
    setBusy(true); setError('')
    try {
      const response = await fetch('/api/auth/password', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ password, newPassword }) })
      if (!response.ok) throw new Error((await response.text()).trim() || 'Ganti password gagal.')
      setOpen(false); setPassword(''); setNewPassword('')
    } catch (e) { setError(e instanceof Error ? e.message : 'Ganti password gagal.') }
    finally { setBusy(false) }
  }
  return <Dialog.Root open={open} onOpenChange={toggle}>
    <Dialog.Trigger asChild><Button variant="outline"><HugeiconsIcon icon={Key01Icon} size={16} />Ganti password</Button></Dialog.Trigger>
    <Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className="file-dialog">
      <Dialog.Title>Ganti password</Dialog.Title><Dialog.Description>Sesi di perangkat lain akan keluar.</Dialog.Description>
      <form onSubmit={event => { event.preventDefault(); void submit() }}>
        <label htmlFor="password-current">Password lama</label><Input id="password-current" type="password" autoComplete="current-password" required maxLength={1024} value={password} disabled={busy} onChange={event => setPassword(event.target.value)} />
        <label htmlFor="password-new">Password baru</label><Input id="password-new" type="password" autoComplete="new-password" required maxLength={1024} value={newPassword} disabled={busy} onChange={event => setNewPassword(event.target.value)} />
        {error && <p role="alert" className="destructive">{error}</p>}
        <div className="file-dialog-actions"><Button type="button" variant="outline" disabled={busy} onClick={() => toggle(false)}>Batal</Button><Button type="submit" disabled={busy}>{busy ? 'Menyimpan…' : 'Simpan'}</Button></div>
      </form>
    </Dialog.Content></Dialog.Portal>
  </Dialog.Root>
}
