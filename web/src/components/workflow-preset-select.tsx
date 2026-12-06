import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { useEffect, useState } from 'react'
import { Dialog } from 'radix-ui'
import { Button } from '@/components/ui/button'
import { navigate } from '@/lib/navigation'
import { newWorkflowURL, workflowPresets, workflowRequest } from '@/lib/workflow'
import type { WorkflowRecord } from '@/lib/workflow'

export function WorkflowPresetSelect({ presets, value, onChange }: {
  presets: WorkflowRecord[]
  value: string
  onChange: (value: string) => void
}) {
  return <label className="workflow-preset-field">Preset pipeline
    <select value={value} onChange={event => onChange(event.target.value)}>
      <option value="">Mulai dari Input Source</option>
      {presets.map(preset => <option key={preset.id} value={preset.id}>{preset.definition.name}</option>)}
    </select>
  </label>
}

export function FileWorkflowForm({ source }: { source: string }) {
  const [presets, setPresets] = useState<WorkflowRecord[] | null>(null)
  const [preset, setPreset] = useState('')
  const [unavailable, setUnavailable] = useState(false)
  useEffect(() => {
    const controller = new AbortController()
    workflowRequest<WorkflowRecord[]>('', 'GET', undefined, controller.signal).then(records => {
      if (!controller.signal.aborted) setPresets(workflowPresets(records))
    }).catch(() => {
      if (!controller.signal.aborted) { setUnavailable(true); setPresets([]) }
    })
    return () => controller.abort()
  }, [])
  return <>
    <Dialog.Title>Buat pipeline</Dialog.Title>
    <Dialog.Description className="media-info-path">Downloads/{source}</Dialog.Description>
    <form onSubmit={event => {
      event.preventDefault()
      if (presets) navigate(newWorkflowURL(source, preset))
    }}>
      {presets ? <WorkflowPresetSelect presets={presets} value={preset} onChange={setPreset} />
        : <LoadingSkeleton label="Memuat preset…" className="workflow-preset-field">
          <Skeleton className="h-3 w-24" /><Skeleton className="h-8 w-full" />
        </LoadingSkeleton>}
      {unavailable && <p role="status" className="compress-hint">Preset tidak bisa dimuat. Kamu bisa mulai dari Input Source.</p>}
      <div className="file-dialog-actions">
        <Dialog.Close asChild><Button type="button" variant="outline">Batal</Button></Dialog.Close>
        <Button type="submit" disabled={!presets}>Lanjutkan</Button>
      </div>
    </form>
  </>
}
