import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { useEffect, useState } from 'react'
import { Dialog } from 'radix-ui'
import { Button } from '@/components/ui/button'
import { navigate } from '@/lib/navigation'
import { newWorkflowURL, workflowPresets, workflowRequest } from '@/lib/workflow'
import type { WorkflowRecord } from '@/lib/workflow'

export function WorkflowPresetSelect({ presets, value, onChange, batch = false, disabled = false }: {
  presets: WorkflowRecord[]
  value: string
  onChange: (value: string) => void
  batch?: boolean
  disabled?: boolean
}) {
  return <label className="workflow-preset-field">Preset pipeline
    <select value={value} disabled={disabled} onChange={event => onChange(event.target.value)}>
      <option value="" disabled={batch}>{batch ? 'Pilih preset' : 'Mulai dari Input Source'}</option>
      {presets.map(preset => <option key={preset.id} value={preset.id}>{preset.definition.name}</option>)}
    </select>
  </label>
}

export function FileWorkflowForm({ sources, busy, setBusy }: {
  sources: string[]
  busy: boolean
  setBusy: (busy: boolean) => void
}) {
  const [presets, setPresets] = useState<WorkflowRecord[] | null>(null)
  const [preset, setPreset] = useState('')
  const [unavailable, setUnavailable] = useState(false)
  const [error, setError] = useState('')
  const batch = sources.length > 1
  useEffect(() => {
    const controller = new AbortController()
    workflowRequest<WorkflowRecord[]>('', 'GET', undefined, controller.signal).then(records => {
      if (!controller.signal.aborted) setPresets(workflowPresets(records).filter(record =>
        !batch || record.definition.nodes.filter(node => node.kind === 'input').length === 1))
    }).catch(() => {
      if (!controller.signal.aborted) { setUnavailable(true); setPresets([]) }
    })
    return () => controller.abort()
  }, [batch])
  async function submit() {
    if (!presets || busy) return
    if (!batch) {
      navigate(newWorkflowURL(sources[0], preset))
      return
    }
    if (!preset || sources.length > 100) return
    setBusy(true)
    setError('')
    try {
      await workflowRequest('/batch', 'POST', { sources, preset })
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
      {presets ? <WorkflowPresetSelect presets={presets} value={preset} onChange={setPreset} batch={batch} disabled={busy || (batch && !presets.length)} />
        : <LoadingSkeleton label="Memuat preset…" className="workflow-preset-field">
          <Skeleton className="h-3 w-24" /><Skeleton className="h-8 w-full" />
        </LoadingSkeleton>}
      {unavailable && <p role="status" className="compress-hint">{batch ? 'Preset tidak bisa dimuat. Buka ulang dialog untuk mencoba lagi.' : 'Preset tidak bisa dimuat. Kamu bisa mulai dari Input Source.'}</p>}
      {batch && presets?.length === 0 && !unavailable && <p role="status" className="compress-hint">Simpan pipeline dengan satu Input Source dan node proses untuk dijadikan preset.</p>}
      {sources.length > 100 && <p role="alert" className="text-destructive">Pilih maksimal 100 video sekaligus.</p>}
      {error && <p role="alert" className="text-destructive">{error}</p>}
      <div className="file-dialog-actions">
        <Dialog.Close asChild><Button type="button" variant="outline" disabled={busy}>Batal</Button></Dialog.Close>
        <Button type="submit" disabled={!presets || busy || (batch && (!preset || sources.length > 100))}>
          {busy ? 'Menyimpan…' : batch ? `Buat ${sources.length} pipeline` : 'Lanjutkan'}
        </Button>
      </div>
    </form>
  </>
}
