import { useId, useState } from 'react'
import { Dialog } from 'radix-ui'
import { ConfirmAction } from '@/components/confirm-action'
import { CompressionFields } from '@/components/compression-fields'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import type { CompressionOptions, CompressionPreset } from '@/lib/compression'

export function CompressionPresetDialog({ options, customPreset, disabled, description, onApply, onSave, onRemove }: {
  options: CompressionOptions
  customPreset?: CompressionPreset
  disabled: boolean
  description: string
  onApply: (options: CompressionOptions) => void
  onSave: (preset: CompressionPreset) => void
  onRemove: (id: string) => void
}) {
  const [open, setOpen] = useState(false)
  const [draft, setDraft] = useState(options)
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const nameId = useId()

  async function save() {
    if (!name.trim() || busy || disabled) return
    setBusy(true)
    setError('')
    try {
      const response = await fetch('/api/compress/presets', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: name.trim(), options: draft }),
      })
      if (!response.ok) throw new Error((await response.text()).trim() || 'Preset gagal disimpan.')
      onSave(await response.json() as CompressionPreset)
      setOpen(false)
    } catch (error) {
      setError(error instanceof Error ? error.message : 'Preset gagal disimpan.')
    } finally {
      setBusy(false)
    }
  }

  async function remove(preset: CompressionPreset) {
    setBusy(true)
    setError('')
    try {
      const response = await fetch(`/api/compress/presets/${encodeURIComponent(preset.id)}/remove`, { method: 'POST' })
      if (!response.ok) throw new Error((await response.text()).trim() || 'Preset gagal dihapus.')
      onRemove(preset.id)
    } finally {
      setBusy(false)
    }
  }

  return <Dialog.Root open={open} onOpenChange={next => {
    if (busy) return
    if (next) {
      setDraft(options)
      setName('')
      setError('')
    }
    setOpen(next)
  }}>
    <Dialog.Trigger asChild><Button type="button" variant="outline" size="sm" disabled={disabled}>Atur preset</Button></Dialog.Trigger>
    <Dialog.Portal>
      <Dialog.Overlay className="file-dialog-overlay" />
      <Dialog.Content className="file-dialog compress-settings-dialog">
        <Dialog.Title>Atur preset</Dialog.Title>
        <Dialog.Description>{description}</Dialog.Description>
        <form onSubmit={event => {
          event.preventDefault()
          event.stopPropagation()
          if (busy || disabled) return
          if ((event.nativeEvent as SubmitEvent).submitter?.getAttribute('value') === 'save') {
            void save()
            return
          }
          onApply(draft)
          setOpen(false)
        }}>
          <CompressionFields options={draft} disabled={busy || disabled} onChange={setDraft} />
          <div className="compress-save-preset">
            <label htmlFor={nameId}>Nama preset baru (opsional)</label>
            <div className="compress-preset-actions">
              <Input id={nameId} maxLength={100} value={name} disabled={busy || disabled} placeholder="Mis. Video hemat" onChange={event => setName(event.target.value)} />
              <Button type="submit" value="save" variant="outline" disabled={busy || disabled || !name.trim()}>Simpan preset</Button>
            </div>
          </div>
          {error && <p role="alert" className="destructive">{error}</p>}
          <div className="file-dialog-actions">
            {customPreset && <ConfirmAction title="Hapus preset?"
              description={`Preset ${customPreset.name} akan dihapus dari server. Job dan file tetap disimpan.`}
              confirmLabel="Hapus preset" onConfirm={() => remove(customPreset)}>
              <Button type="button" variant="ghost" disabled={busy || disabled}>Hapus preset</Button>
            </ConfirmAction>}
            <Dialog.Close asChild><Button type="button" variant="outline" disabled={busy}>Batal</Button></Dialog.Close>
            <Button type="submit" disabled={busy || disabled}>Terapkan</Button>
          </div>
        </form>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>
}
