import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { useEffect, useState } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { CodeIcon } from '@hugeicons/core-free-icons'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

export function SettingsPanel() {
  const [values, setValues] = useState<Record<string, string> | null>(null)
  const [error, setError] = useState(false)
  const [attempt, setAttempt] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    fetch('/api/settings/environment', { signal: controller.signal, cache: 'no-store' }).then(async response => {
      if (!response.ok) throw new Error()
      const data = await response.json() as Record<string, string>
      if (!controller.signal.aborted) setValues(data)
    }).catch(() => {
      if (!controller.signal.aborted) setError(true)
    })
    return () => controller.abort()
  }, [attempt])

  const entries = Object.entries(values ?? {})
  return <section className="settings-section" aria-labelledby="settings-env">
    <header className="settings-heading">
      <HugeiconsIcon icon={CodeIcon} size={18} aria-hidden="true" />
      <h2 id="settings-env">Konfigurasi .env</h2>
      <Badge variant="outline" className="settings-read-only">Baca saja</Badge>
    </header>
    {error ? <div className="settings-row">
      <p role="alert">Konfigurasi gagal dimuat.</p>
      <Button variant="outline" size="sm" onClick={() => { setError(false); setAttempt(count => count + 1) }}>Coba lagi</Button>
    </div> : values === null ? <LoadingSkeleton label="Memuat konfigurasi…" className="divide-y">
      {[1, 2, 3, 4].map(row => <div key={row} className="grid grid-cols-2 gap-4 px-4 py-3">
        <Skeleton className="h-3 w-2/3" /><Skeleton className="h-3 w-1/2" />
      </div>)}
    </LoadingSkeleton>
      : entries.length === 0 ? <p className="settings-message">Belum ada nilai konfigurasi yang ditetapkan.</p>
        : <table className="settings-environment" aria-labelledby="settings-env">
          <thead><tr><th scope="col">Variabel</th><th scope="col">Nilai</th></tr></thead>
          <tbody>{entries.map(([key, value]) => <tr key={key}>
            <th scope="row"><code>{key}</code></th>
            <td><code>{value}</code></td>
          </tr>)}</tbody>
        </table>}
  </section>
}
