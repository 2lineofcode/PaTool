import { LoadingLines } from '@/components/ui/skeleton'
import { useEffect, useRef, useState } from 'react'
import { Dialog } from 'radix-ui'
import { HugeiconsIcon } from '@hugeicons/react'
import { GpuIcon, RefreshIcon } from '@hugeicons/core-free-icons'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

export function GpuDialog({ name }: { name: string }) {
  const [output, setOutput] = useState('')
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const request = useRef<AbortController | null>(null)

  useEffect(() => () => request.current?.abort(), [])

  async function load() {
    if (request.current) return
    const controller = new AbortController()
    request.current = controller
    setLoading(true)
    setError('')
    try {
      const response = await fetch('/api/gpu/snapshot', { signal: controller.signal, cache: 'no-store' })
      const text = await response.text()
      if (!response.ok) throw new Error(text.trim() || 'Info GPU gagal dimuat.')
      if (!controller.signal.aborted) setOutput(text.trimEnd())
    } catch (e) {
      if (!controller.signal.aborted) setError(e instanceof Error ? e.message : 'Info GPU gagal dimuat.')
    } finally {
      if (request.current === controller) {
        request.current = null
        setLoading(false)
      }
    }
  }

  return <Dialog.Root onOpenChange={open => {
    if (open) {
      void load()
    } else {
      request.current?.abort()
      request.current = null
      setOutput('')
      setError('')
      setLoading(false)
    }
  }}>
    <Dialog.Trigger asChild>
      <Badge asChild variant="outline" className="gpu-trigger h-7 gap-1.5 border-transparent bg-[#E2F4E7] px-2.5 text-sm font-semibold text-green-950 hover:border-green-700 focus-visible:ring-1 [&>svg]:size-3.5!">
        <button type="button" aria-label={`Buka nvidia-smi untuk ${name}`}><HugeiconsIcon icon={GpuIcon} aria-hidden="true" /><span>{name}</span></button>
      </Badge>
    </Dialog.Trigger>
    <Dialog.Portal>
      <Dialog.Overlay className="file-dialog-overlay" />
      <Dialog.Content className="file-dialog gpu-dialog">
        <Dialog.Title>nvidia-smi</Dialog.Title>
        <Dialog.Description className="sr-only">Status GPU {name}</Dialog.Description>
        {error && <p role="alert" className="destructive">{error}</p>}
        {loading && !output && <LoadingLines label="Memuat info GPU…" count={6} className="rounded-lg border p-3" />}
        {output && <pre tabIndex={0} aria-label="Output nvidia-smi" className="max-h-[55svh] overflow-auto rounded-lg border bg-muted/40 p-3 text-xs leading-relaxed">{output}</pre>}
        <div className="file-dialog-actions items-center">
          {loading && output && <span className="sr-only" role="status">Memperbarui info GPU…</span>}
          <Button type="button" variant="outline" disabled={loading} onClick={() => void load()}><HugeiconsIcon icon={RefreshIcon} aria-hidden="true" />Refresh</Button>
          <Dialog.Close asChild><Button type="button" variant="outline">Tutup</Button></Dialog.Close>
        </div>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>
}
