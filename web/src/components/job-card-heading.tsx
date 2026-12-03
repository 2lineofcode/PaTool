import type { ComponentProps } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { Badge } from '@/components/ui/badge'

export function JobCardHeading({ input, detail, icon, status, statusLabel }: {
  input: string
  detail?: string
  icon: ComponentProps<typeof HugeiconsIcon>['icon']
  status: string
  statusLabel: string
}) {
  return <div className="compress-job-heading">
    <div className="job-file">
      <strong title={input}>{input.split('/').pop()}</strong>
      {detail && <div className="job-detail"><HugeiconsIcon icon={icon} size={14} aria-hidden="true" /><span>{detail}</span></div>}
    </div>
    <Badge variant="outline" className="job-status" data-state={status}>{statusLabel}</Badge>
  </div>
}
