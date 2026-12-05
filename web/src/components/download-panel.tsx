import { Button } from '@/components/ui/button'

export function DownloadPanel() {
  return <div className="download-workspace">
    <div className="browser-mobile-toolbar">
      <Button asChild variant="outline"><a href="/api/browser/">Buka Browser langsung</a></Button>
    </div>
    <div className="remote-browser">
      <iframe title="Browser remote Chromium" src="/api/browser/" allow="autoplay; fullscreen; clipboard-read; clipboard-write" />
    </div>
  </div>
}
