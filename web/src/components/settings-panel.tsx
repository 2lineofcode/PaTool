import { PasswordDialog } from '@/components/password-dialog'
import { ThemeSwitch } from '@/components/theme-switch'

export function SettingsPanel() {
  return <div className="settings-panel">
    <section className="settings-section" aria-labelledby="settings-appearance">
      <h2 id="settings-appearance">Tampilan</h2>
      <div className="settings-row">
        <div><h3>Tema</h3><p>Pilih tampilan aplikasi. System mengikuti tema perangkat.</p></div>
        <ThemeSwitch showLabel />
      </div>
    </section>
    <section className="settings-section" aria-labelledby="settings-security">
      <h2 id="settings-security">Keamanan</h2>
      <div className="settings-row">
        <div><h3>Password</h3><p>Perbarui password akun. Sesi di perangkat lain akan keluar.</p></div>
        <PasswordDialog />
      </div>
    </section>
  </div>
}
