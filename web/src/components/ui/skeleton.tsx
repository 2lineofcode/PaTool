import { cn } from "cn"
import type { ComponentProps, ReactNode } from "react"

function Skeleton({ className, ...props }: ComponentProps<"div">) {
  return (
    <div
      data-slot="skeleton"
      className={cn("rounded-md", className)}
      aria-hidden="true"
      {...props}
    />
  )
}

function LoadingSkeleton({ label, className, children }: { label: string; className?: string; children: ReactNode }) {
  return <div className={className}>
    <span className="sr-only" role="status">{label}</span>
    {children}
  </div>
}

function LoadingLines({ label, count = 4, className }: { label: string; count?: number; className?: string }) {
  return <LoadingSkeleton label={label} className={cn("grid gap-3", className)}>
    {Array.from({ length: count }, (_, index) =>
      <Skeleton key={index} className={cn("h-3", ["w-4/5", "w-3/5", "w-11/12", "w-2/3"][index % 4])} />
    )}
  </LoadingSkeleton>
}

export { Skeleton, LoadingSkeleton, LoadingLines }
