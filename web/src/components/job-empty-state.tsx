import type { ComponentProps } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

export function JobEmptyState({ loading, icon, title, description, pickerId, label, disabled }: {
  loading: boolean
  icon: ComponentProps<typeof HugeiconsIcon>['icon']
  title: string
  description: string
  pickerId: string
  label: string
  disabled: boolean
}) {
  if (loading) return <>
    <span className="sr-only" role="status">Memuat riwayat…</span>
    <div aria-busy="true" className="grid w-full content-start gap-3 p-3">
      {[1, 2, 3].map(row => <div key={row} className="grid gap-3 rounded-lg border bg-card p-4">
        <div className="flex items-center gap-3">
          <Skeleton className="size-8 shrink-0" />
          <Skeleton className="h-3 w-1/3" />
          <Skeleton className="ml-auto h-5 w-16 rounded-full" />
        </div>
        <Skeleton className="h-3 w-2/3" />
        <Skeleton className="h-6 w-24" />
      </div>)}
    </div>
  </>
  return <div className="job-empty">
    <span className="job-empty-icon"><HugeiconsIcon icon={icon} size={28} aria-hidden="true" /></span>
    <div role="status"><h3>{title}</h3><p>{description}</p></div>
    <Button variant="outline" disabled={disabled} onClick={() => document.getElementById(pickerId)?.click()}>{label}</Button>
  </div>
}
