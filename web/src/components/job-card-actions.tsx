import { useRef, useState } from 'react'
import { Dialog } from 'radix-ui'
import { HugeiconsIcon } from '@hugeicons/react'
import { MoreVerticalIcon, FolderOpenIcon, File01Icon, Delete02Icon, FileRemoveIcon, InformationCircleIcon } from '@hugeicons/core-free-icons'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuTrigger, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator } from '@/components/ui/dropdown-menu'
import { ConfirmDialog } from '@/components/confirm-action'
import type { Confirmation } from '@/components/confirm-action'
import { navigate } from '@/lib/navigation'
import { deleteJobFile, jobFileURL } from '@/lib/job-actions'
import { FileInfo } from '@/components/file-info'

export function JobCardActions({ engine, id, output, outputLabel, hasLog, canRemove, busy, fileDeleted, onRemove, onFileDeleted }: {
  engine: 'subtitle' | 'compress' | 'kiyo' | 'keep'
  id: string
  output?: string
  outputLabel?: string
  hasLog: boolean
  canRemove: boolean
  busy: boolean
  fileDeleted: boolean
  onRemove: () => Promise<void>
  onFileDeleted: () => void
}) {
  const [open, setOpen] = useState(false)
  const [infoOpen, setInfoOpen] = useState(false)
  const [pending, setPending] = useState<Confirmation | null>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const label = outputLabel ? ` (${outputLabel})` : ''
  return <div className="ml-auto flex items-center gap-2">
    {canRemove && <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => {
      void onRemove().catch(() => { /* The queue already displays the error. */ })
    }}><HugeiconsIcon icon={Delete02Icon} size={16} />Hapus Riwayat</Button>}
    <DropdownMenu open={open} onOpenChange={setOpen}>
      <DropdownMenuTrigger asChild><Button ref={trigger} variant="ghost" size="icon" aria-label="Aksi lainnya" title="Aksi lainnya" disabled={busy}><HugeiconsIcon icon={MoreVerticalIcon} size={18} /></Button></DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-48" onCloseAutoFocus={event => { if (infoOpen || pending) event.preventDefault() }}>
        <DropdownMenuItem disabled={!output || fileDeleted} onSelect={() => { if (output) navigate(jobFileURL(output, location.href)) }}><HugeiconsIcon icon={FolderOpenIcon} size={16} />Buka di Files{label}</DropdownMenuItem>
        <DropdownMenuItem disabled={!output || fileDeleted} onSelect={() => setInfoOpen(true)}><HugeiconsIcon icon={InformationCircleIcon} size={16} />File Info{label}</DropdownMenuItem>
        <DropdownMenuItem disabled={!hasLog} asChild><a href={`#log?engine=${engine}&id=${encodeURIComponent(id)}`}><HugeiconsIcon icon={File01Icon} size={16} />Lihat Log</a></DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem disabled={!canRemove || !output || fileDeleted || busy} variant="destructive" onSelect={() => {
          if (!output) return
          setPending({
            title: 'Hapus file hasil?',
            description: `File hasil Downloads/${output} bisa dipulihkan dari Trash di Files dalam 3 hari.`,
            confirmLabel: 'Pindahkan ke Trash',
            focusConfirm: true,
            onConfirm: async () => {
              await deleteJobFile(output)
              onFileDeleted()
            },
          })
        }}><HugeiconsIcon icon={FileRemoveIcon} size={16} />Hapus File{label}</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
    <ConfirmDialog pending={pending} onOpenChange={open => { if (!open) setPending(null) }} returnFocus={trigger} />
    <Dialog.Root open={infoOpen} onOpenChange={setInfoOpen}>
      <Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className="file-dialog" onCloseAutoFocus={event => { event.preventDefault(); trigger.current?.focus() }}>
        <Dialog.Title>File Info</Dialog.Title><Dialog.Description className="media-info-path">Downloads/{output}</Dialog.Description>
        {infoOpen && output && <FileInfo key={output} path={output} />}
        <div className="file-dialog-actions"><Dialog.Close asChild><Button variant="outline">Tutup</Button></Dialog.Close></div>
      </Dialog.Content></Dialog.Portal>
    </Dialog.Root>
  </div>
}
