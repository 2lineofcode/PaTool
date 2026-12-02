export function DownloadPanel() {
  return <div className="download-workspace">
    <div className="remote-browser">
      <iframe title="Browser remote Chromium" src="/api/browser/" allow="autoplay; fullscreen; clipboard-read; clipboard-write" />
    </div>
  </div>
}
