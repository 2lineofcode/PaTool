import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import '@/workflow.css'

export function WorkflowListSkeleton() {
  return <>
    <p role="status" className="sr-only">Memuat pipeline…</p>
    <ul className="workflow-list workflow-list-loading" aria-hidden="true">
      {[1, 2, 3, 4].map(card => <li key={card} className="workflow-list-card">
        <div className="workflow-card-head">
          <Skeleton className="size-[34px] shrink-0" />
          <Skeleton className="h-3.5 w-28" />
        </div>
        <div className="workflow-card-meta">
          <div className="grid gap-2">
            <Skeleton className="h-2.5 w-16" />
            <Skeleton className="h-3 w-28" />
          </div>
          <Skeleton className="h-[26px] w-16" />
        </div>
        <div className="workflow-card-progress">
          <Skeleton className="h-2.5 w-20" />
          <Skeleton className="h-2.5 w-3/4" />
        </div>
        <div className="workflow-card-footer">
          <Skeleton className="h-5 w-14 rounded-full" />
          <Skeleton className="h-5 w-24 rounded-full" />
        </div>
      </li>)}
    </ul>
  </>
}

export function WorkflowDetailSkeleton() {
  return <section className="workflow-detail">
    <LoadingSkeleton label="Memuat pipeline…" className="contents">
      <div className="workflow-toolbar">
        <Skeleton className="h-8 w-64 max-w-full" />
        <div className="workflow-actions">
          {[1, 2, 3].map(button => <Skeleton key={button} className="size-8" />)}
        </div>
      </div>
      <div className="workflow-editor">
        <div className="workflow-canvas grid place-items-center p-4">
          <div className="flex w-full max-w-3xl gap-4">
            {[1, 2, 3].map(node => <div key={node} className="grid min-w-0 flex-1 gap-3 rounded-lg border bg-card p-3">
              <Skeleton className="h-6 w-3/4" />
              <Skeleton className="h-3 w-full" />
              <Skeleton className="h-3 w-1/2" />
            </div>)}
          </div>
        </div>
      </div>
    </LoadingSkeleton>
  </section>
}
