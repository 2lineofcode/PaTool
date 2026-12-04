import { useEffect, useRef, useState } from 'react'
import { Dialog } from 'radix-ui'
import { Button } from '@/components/ui/button'
import { createOutputJob } from '@/lib/job-actions'
import type { OutputConflict } from '@/lib/job-actions'

export function useOutputConflict() {
  const [conflict, setConflict] = useState<OutputConflict | null>(null)
  const resolve = useRef<((choice: 'new' | 'overwrite' | null) => void) | null>(null)
  const mounted = useRef(true)
  useEffect(() => {
    mounted.current = true
    return () => { mounted.current = false; resolve.current?.(null) }
  }, [])
  function choose(choice: 'new' | 'overwrite' | null) {
    resolve.current?.(choice)
    resolve.current = null
    setConflict(null)
  }
  function submit<T>(endpoint: string, payload: object) {
    return createOutputJob<T>(endpoint, payload, value => new Promise(resolveChoice => {
      if (!mounted.current) { resolveChoice(null); return }
      resolve.current = resolveChoice
      setConflict(value)
    }))
  }
  const dialog = <Dialog.Root open={!!conflict} onOpenChange={open => { if (!open) choose(null) }}>
    <Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className="file-dialog">
      <Dialog.Title>Nama file hasil sudah ada</Dialog.Title>
      <Dialog.Description className="media-info-path">{conflict && (conflict.paths ?? [conflict.path]).map(path => <span className="block" key={path}>Downloads/{path}</span>)}</Dialog.Description>
      <p className="compress-hint">Buat file baru dengan akhiran angka, atau timpa hasil lama setelah proses baru berhasil. File sumber tetap disimpan.</p>
      {conflict && !conflict.canOverwrite && <p className="compress-hint">Nama ini masih dipakai job lain atau bukan file biasa, sehingga tidak bisa ditimpa.</p>}
      <div className="file-dialog-actions">
        <Button variant="outline" onClick={() => choose(null)}>Batal</Button>
        <Button variant="outline" onClick={() => choose('new')}>Buat file baru</Button>
        <Button variant="destructive" disabled={!conflict?.canOverwrite} onClick={() => choose('overwrite')}>Timpa file</Button>
      </div>
    </Dialog.Content></Dialog.Portal>
  </Dialog.Root>
  return { submit, dialog }
}
