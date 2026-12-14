import { useState } from 'react'
import { Dialog } from 'radix-ui'
import { Button } from '@/components/ui/button'
import { navigate } from '@/lib/navigation'
import { defaultWorkflowPreset, newWorkflowURL, workflowPresetDefinition, workflowPresets, workflowRequest } from '@/lib/workflow'

export function WorkflowPresetSelect({ value, onChange, disabled = false }: {
  value: string
  onChange: (value: string) => void
  disabled?: boolean
}) {
  return <label className="workflow-preset-field">Preset pipeline
    <select value={value} disabled={disabled} onChange={event => onChange(event.target.value)}>
      {Object.entries(workflowPresets).map(([id, { label }]) => <option key={id} value={id}>{label}</option>)}
    </select>
  </label>
}

export function FileWorkflowForm({ sources, busy, setBusy }: {
  sources: string[]
  busy: boolean
  setBusy: (busy: boolean) => void
}) {
  const [preset, setPreset] = useState<string>(defaultWorkflowPreset)
  const [error, setError] = useState('')
  const batch = sources.length > 1
  async function submit() {
    if (busy) return
    if (!batch) {
      navigate(newWorkflowURL(sources[0], preset))
      return
    }
    const definition = workflowPresetDefinition(preset)
    if (!definition || sources.length > 100) return
    setBusy(true)
    setError('')
    try {
      await workflowRequest('/batch', 'POST', { sources, definition })
      navigate('#pipeline')
    } catch (error) {
      setError((error as Error).message)
    } finally {
      setBusy(false)
    }
  }
  return <>
    <Dialog.Title>Buat pipeline</Dialog.Title>
    <Dialog.Description className="media-info-path">{batch
      ? `${sources.length} video dipilih. Satu draf pipeline akan dibuat untuk setiap video.`
      : `Downloads/${sources[0]}`}</Dialog.Description>
    <form onSubmit={event => {
      event.preventDefault()
      void submit()
    }}>
      <WorkflowPresetSelect value={preset} onChange={setPreset} disabled={busy} />
      {sources.length > 100 && <p role="alert" className="text-destructive">Pilih maksimal 100 video sekaligus.</p>}
      {error && <p role="alert" className="text-destructive">{error}</p>}
      <div className="file-dialog-actions">
        <Dialog.Close asChild><Button type="button" variant="outline" disabled={busy}>Batal</Button></Dialog.Close>
        <Button type="submit" disabled={busy || sources.length > 100}>
          {busy ? 'Menyimpan…' : batch ? `Buat ${sources.length} pipeline` : 'Lanjutkan'}
        </Button>
      </div>
    </form>
  </>
}
