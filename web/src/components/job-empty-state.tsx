import type { ComponentProps } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { Button } from '@/components/ui/button'

export function JobEmptyState({ loading, icon, title, description, pickerId, label, disabled }: {
  loading: boolean
  icon: ComponentProps<typeof HugeiconsIcon>['icon']
  title: string
  description: string
  pickerId: string
  label: string
  disabled: boolean
}) {
  return <div className="job-empty" aria-busy={loading}>
    <span className="job-empty-icon"><HugeiconsIcon icon={icon} size={28} aria-hidden="true" /></span>
    <div role="status"><h3>{loading ? 'Memuat riwayat…' : title}</h3><p>{loading ? 'Mengambil status proses dan hasil terakhir.' : description}</p></div>
    {!loading && <Button variant="outline" disabled={disabled} onClick={() => document.getElementById(pickerId)?.click()}>{label}</Button>}
  </div>
}
