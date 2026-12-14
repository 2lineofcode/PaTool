import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { lazy, Suspense, useCallback, useEffect, useRef, useState } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { ClapperboardIcon } from '@hugeicons/core-free-icons'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { ThemeSwitch } from '@/components/theme-switch'

const App = lazy(() => import('@/App'))
type Status = { setupRequired: boolean; authenticated: boolean; username: string }

export function AuthGate() {
  const [status, setStatus] = useState<Status | null>(null)
  const [statusError, setStatusError] = useState('')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [setupKey, setSetupKey] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const controller = useRef<AbortController | null>(null)
  const refresh = useCallback(async (verifyLogin = false) => {
    if (!verifyLogin && controller.current && !controller.current.signal.aborted) return
    controller.current?.abort()
    const request = new AbortController(); controller.current = request
    try {
      const signal = AbortSignal.any([request.signal, AbortSignal.timeout(10_000)])
      const response = await fetch('/api/auth/status', { cache: 'no-store', signal })
      if (!response.ok) throw new Error('Auth tidak tersedia.')
      const result: Status = await response.json()
      if (request.signal.aborted) return
      setStatus(result)
      setStatusError('')
      if (verifyLogin && !result.authenticated) {
        setError('Sesi login tidak terbaca. Pastikan browser mengizinkan cookie untuk PaTool, lalu coba lagi.')
      }
    } catch (e) {
      if (!request.signal.aborted) setStatusError(e instanceof Error ? e.message : 'Koneksi terputus.')
    }
    finally { if (controller.current === request) controller.current = null }
  }, [])
  useEffect(() => {
    void refresh()
    const timer = window.setInterval(() => void refresh(), 15000)
    const focus = () => void refresh()
    window.addEventListener('focus', focus)
    return () => { controller.current?.abort(); clearInterval(timer); window.removeEventListener('focus', focus) }
  }, [refresh])
  async function submit() {
    setBusy(true); setError('')
    setStatusError('')
    try {
      const response = await fetch(`/api/auth/${status?.setupRequired ? 'setup' : 'login'}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ username, password, ...(status?.setupRequired ? { setupKey: setupKey.trim() } : {}) }) })
      if (!response.ok) throw new Error((await response.text()).trim())
      setPassword(''); setSetupKey(''); await refresh(true)
    } catch (e) { setError(e instanceof Error ? e.message : 'Login gagal.') }
    finally { setBusy(false) }
  }
  async function logout() {
    const response = await fetch('/api/auth/logout', { method: 'POST' })
    if (!response.ok) throw new Error('Logout gagal. Coba lagi.')
    controller.current?.abort()
    setStatus(null)
    setStatusError('')
    setPassword(''); setError(''); await refresh()
  }
  if (status?.authenticated) return <Suspense fallback={<LoadingSkeleton label="Memuat aplikasi…" className="workspace-shell">
    <div className="mini-sidebar" aria-hidden="true">
      {[1, 2, 3, 4].map(item => <Skeleton key={item} className="size-9" />)}
    </div>
    <div className="workspace-body">
      <div className="topbar"><Skeleton className="h-5 w-32" /></div>
      <div className="grid grid-cols-3 gap-3 py-4">
        {[1, 2, 3].map(card => <Skeleton key={card} className="h-28" />)}
      </div>
    </div>
  </LoadingSkeleton>}><App onLogout={logout} /></Suspense>
  const title = status ? status.setupRequired ? 'Buat akun' : 'Login' : null
  const notice = error || statusError
  return <div className="auth-screen"><div className="auth-theme"><ThemeSwitch /></div><section className="auth-card" aria-label={title ?? 'Patool'}>
    <div className="auth-brand"><HugeiconsIcon icon={ClapperboardIcon} size={26} /><span>patool</span></div>
    {title && <h1>{title}</h1>}
    {status ? <form onSubmit={event => { event.preventDefault(); void submit() }}>
      {status.setupRequired && <><p className="compress-hint">Kunci setup ada di server: <code>.appdata/setup-token</code></p><label htmlFor="auth-setup">Kunci setup</label><Input id="auth-setup" type="password" autoComplete="off" required value={setupKey} disabled={busy} onChange={event => setSetupKey(event.target.value)} /></>}
      <label htmlFor="auth-username">Username</label><Input id="auth-username" autoComplete="username" autoCapitalize="none" spellCheck={false} pattern="[a-zA-Z0-9_.\-]{1,64}" title="Maksimal 64 karakter: huruf, angka, titik, garis bawah atau tanda minus" maxLength={64} required value={username} disabled={busy} onChange={event => setUsername(event.target.value)} />
      <label htmlFor="auth-password">Password</label><Input id="auth-password" type="password" autoComplete={status.setupRequired ? 'new-password' : 'current-password'} maxLength={1024} required value={password} disabled={busy} onChange={event => setPassword(event.target.value)} />
      {notice && <p role="alert" className="destructive">{notice}</p>}
      <Button type="submit" disabled={busy}>{busy ? 'Memproses…' : status.setupRequired ? 'Buat akun' : 'Masuk'}</Button>
    </form> : <>{statusError ? <><p role="alert" className="destructive">{statusError}</p><Button variant="outline" onClick={() => void refresh()}>Coba lagi</Button></> : <LoadingSkeleton label="Memeriksa sesi…" className="grid gap-3">
      <Skeleton className="h-3 w-20" /><Skeleton className="h-8 w-full" />
      <Skeleton className="h-3 w-16" /><Skeleton className="h-8 w-full" />
      <Skeleton className="mt-2 h-8 w-full" />
    </LoadingSkeleton>}</>}
  </section></div>
}
