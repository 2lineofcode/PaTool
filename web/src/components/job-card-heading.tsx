import type { ComponentProps } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { Badge } from '@/components/ui/badge'

export function JobCardHeading({ input, detail, icon, status, statusLabel }: {
  input: string
  detail?: readonly string[]
  icon: ComponentProps<typeof HugeiconsIcon>['icon']
  status: string
  statusLabel: string
}) {
  return <div className="compress-job-heading">
    <div className="job-file">
      <strong title={input}>{input.split('/').pop()}</strong>
      {!!detail?.length && <div className="job-detail">{detail.map((label, index) => (
        <Badge key={`${index}/${label}`} variant="secondary" className="h-auto min-h-5 max-w-full whitespace-normal leading-tight">
          {index === 0 && <HugeiconsIcon icon={icon} size={12} aria-hidden="true" data-icon="inline-start" />}
          <span className="min-w-0 wrap-anywhere">{label}</span>
        </Badge>
      ))}</div>}
    </div>
    <Badge variant="outline" className="job-status" data-state={status}>{statusLabel}</Badge>
  </div>
}
