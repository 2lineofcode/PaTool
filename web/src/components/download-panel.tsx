import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { useState } from 'react'
import { Button } from '@/components/ui/button'

export function DownloadPanel() {
  const [ready, setReady] = useState(false)
  return <div className="download-workspace">
    <div className="browser-mobile-toolbar">
      <Button asChild variant="outline"><a href="/api/browser/">Buka Browser langsung</a></Button>
    </div>
    <div className="remote-browser relative">
      {!ready && <LoadingSkeleton label="Memuat Browser…" className="pointer-events-none absolute inset-0 grid grid-rows-[auto_1fr] gap-3 bg-background p-3">
        <Skeleton className="h-7 w-full" />
        <Skeleton className="h-full w-full" />
      </LoadingSkeleton>}
      <iframe title="Browser remote Chromium" src="/api/browser/" onLoad={() => setReady(true)} allow="autoplay; fullscreen; clipboard-read; clipboard-write" />
    </div>
  </div>
}
