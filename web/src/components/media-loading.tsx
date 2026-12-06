import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'

export function VideoLoading() {
  return <LoadingSkeleton label="Memuat player…" className="grid gap-3">
    <Skeleton className="aspect-video max-h-[55vh] w-full" />
    <Skeleton className="h-3 w-full" />
  </LoadingSkeleton>
}

export function ComparisonLoading() {
  return <LoadingSkeleton label="Memuat pembanding…" className="grid gap-3">
    <div className="comparison-screens">
      <Skeleton className="aspect-video w-full" />
      <Skeleton className="aspect-video w-full" />
    </div>
    <Skeleton className="h-3 w-full" />
  </LoadingSkeleton>
}
