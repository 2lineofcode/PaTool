import { useEffect, useState } from 'react'
import { Switch } from 'radix-ui'
import { HugeiconsIcon } from '@hugeicons/react'
import { ChromeIcon, CodeIcon, LockKeyIcon, PaintBoardIcon } from '@hugeicons/core-free-icons'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { PasswordDialog } from '@/components/password-dialog'
import { ThemeSwitch } from '@/components/theme-switch'

function EnvironmentSettings() {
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
    </div> : values === null ? <p className="settings-message" role="status">Memuat konfigurasi…</p>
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

export function SettingsPanel({ active, keepBrowserConnected, onKeepBrowserConnectedChange }: {
  active: boolean
  keepBrowserConnected: boolean
  onKeepBrowserConnectedChange: (checked: boolean) => void
}) {
  return <div className="settings-panel">
    <section className="settings-section" aria-labelledby="settings-appearance">
      <header className="settings-heading"><HugeiconsIcon icon={PaintBoardIcon} size={18} aria-hidden="true" /><h2 id="settings-appearance">Tampilan</h2></header>
      <div className="settings-row">
        <div><h3>Tema</h3><p>System mengikuti tema perangkat.</p></div>
        <ThemeSwitch showLabel />
      </div>
    </section>
    <section className="settings-section" aria-labelledby="settings-security">
      <header className="settings-heading"><HugeiconsIcon icon={LockKeyIcon} size={18} aria-hidden="true" /><h2 id="settings-security">Keamanan</h2></header>
      <div className="settings-row">
        <div><h3>Password akun</h3><p>Ganti password untuk mengakhiri sesi di perangkat lain.</p></div>
        <PasswordDialog />
      </div>
    </section>
    <section className="settings-section col-span-full" aria-labelledby="settings-browser">
      <header className="settings-heading"><HugeiconsIcon icon={ChromeIcon} size={18} aria-hidden="true" /><h2 id="settings-browser">Browser</h2></header>
      <div className="settings-row">
        <div>
          <h3><label htmlFor="keep-browser-connected">Pertahankan koneksi Browser saat pindah halaman</label></h3>
          <p id="keep-browser-connected-description">Kembali ke Browser lebih cepat dengan membiarkan tampilan Chromium tetap terhubung.</p>
        </div>
        <Switch.Root id="keep-browser-connected" aria-describedby="keep-browser-connected-description" checked={keepBrowserConnected} onCheckedChange={onKeepBrowserConnectedChange} className="flex h-5 w-9 cursor-pointer items-center rounded-full border border-border bg-muted px-0.5 data-[state=checked]:bg-primary">
          <Switch.Thumb className="size-3.5 rounded-full bg-muted-foreground transition-transform data-[state=checked]:translate-x-4 data-[state=checked]:bg-primary-foreground" />
        </Switch.Root>
      </div>
    </section>
    {active && <EnvironmentSettings />}
  </div>
}
