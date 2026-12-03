import { useStoredPreference } from '@/lib/use-stored-preference'
import { Checkbox } from 'radix-ui'
import { HugeiconsIcon } from '@hugeicons/react'
import { Tick02Icon } from '@hugeicons/core-free-icons'

export function useHideCompleted(queue: 'subtitle' | 'compress' | 'kiyo' | 'keep') {
  return useStoredPreference(`patool-hide-completed-${queue}`, false)
}

export function JobQueueHeading({ count, hideCompleted, onHideCompletedChange }: {
  count: number
  hideCompleted: boolean
  onHideCompletedChange: (checked: boolean) => void
}) {
  return <div className="compress-heading">
    <h2>Antrean &amp; hasil <span className="job-count">{count}</span></h2>
    <label className="compress-hint flex cursor-pointer items-center gap-2">
      <Checkbox.Root checked={hideCompleted} onCheckedChange={checked => onHideCompletedChange(checked === true)} className="size-4 rounded-sm border border-input data-[state=checked]:border-primary data-[state=checked]:bg-primary data-[state=checked]:text-primary-foreground">
        <Checkbox.Indicator className="flex items-center justify-center"><HugeiconsIcon icon={Tick02Icon} size={12} aria-hidden="true" /></Checkbox.Indicator>
      </Checkbox.Root>
      Sembunyikan job selesai
    </label>
  </div>
}
