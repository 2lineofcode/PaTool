import { lazy, Suspense, useCallback, useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { Dialog } from 'radix-ui'
import { HugeiconsIcon } from '@hugeicons/react'
import { ArrowRight01Icon, Home01Icon, Video01Icon, SubtitleIcon, CheckmarkCircle02Icon, CancelCircleIcon, ChromeIcon, FolderOpenIcon, TranslateIcon, Layers01Icon, Logout01Icon, Settings01Icon, ClapperboardIcon, TerminalIcon, Cancel01Icon, UserCircleIcon, MoreVerticalIcon, GpuIcon } from '@hugeicons/core-free-icons'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { DropdownMenu, DropdownMenuTrigger, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator } from '@/components/ui/dropdown-menu'
import { ServerFooter } from '@/components/server-footer'
import { SettingsPanel } from '@/components/settings-panel'
import { KiyoPanel } from '@/components/kiyo-panel'
import { SubtitlePanel } from '@/components/subtitle-panel'
import { DownloadPanel } from '@/components/download-panel'
import { useStoredPreference } from '@/lib/use-stored-preference'
import { CompressPanel } from '@/components/compress-panel'
import { UploadQueue, useUploadQueue } from '@/components/upload-queue'
import { FileExplorer } from '@/components/file-explorer'
import { JobLogPage } from '@/components/job-log-page'
import { RecentJobs } from '@/components/recent-jobs'
import { downloadBytes } from '@/lib/downloads'
import { parsePage } from '@/lib/navigation'

const HostTerminal = lazy(() => import('@/components/host-terminal'))

type Service = { id: string; name: string; description: string; category: string; port: number; path: string; internal: boolean; online: boolean; latencyMs: number; version?: string; queueEnabled?: boolean }
type JobActivity = Record<string, { active: number; running: number }>
type Snapshot = { services: Service[]; checkedAt: string; downloadsBytes: number | null }
const settings = { id: 'settings', name: 'Settings', icon: Settings01Icon } as const
const navigation = [
  { id: 'home', name: 'Home', icon: Home01Icon },
  { id: 'download', name: 'Browser', icon: ChromeIcon, service: 'browser', engine: 'Chromium', description: 'Jelajahi dan unduh media' },
  { id: 'subtitle', name: 'Subtitle', icon: SubtitleIcon, service: 'whisper', engine: 'Whisper ASR', description: 'Transkripsi dan terjemahan' },
  { id: 'compress', name: 'Compress', icon: Layers01Icon, service: 'ffmate', engine: 'FFmate', description: 'Kompres video dan buat sampel' },
  { id: 'kiyo', name: 'Kiyo / LTX', icon: Video01Icon, service: 'kiyo', engine: 'Kukkiri', description: 'Restorasi video' },
  { id: 'keep', name: 'Restorasi wajah', icon: UserCircleIcon, service: 'restore', engine: 'CodeFormer', description: 'Perbaiki detail wajah di foto' },
  { id: 'files', name: 'Files', icon: FolderOpenIcon, engine: 'Patool', description: 'Kelola file di server' },
] as const


export default function App({ onLogout }: { onLogout: () => Promise<void> }) {
  const [loggingOut, setLoggingOut] = useState(false)
  const menuTrigger = useRef<HTMLButtonElement>(null)
  const [terminalOpen, setTerminalOpen] = useState(false)
  const [terminalHost, setTerminalHost] = useState<HTMLDivElement | null>(null)
  const attachTerminal = useCallback((slot: HTMLDivElement | null) => {
    if (!slot) return
    if (terminalHost) {
      if (terminalHost.parentNode !== slot) slot.append(terminalHost)
      return
    }
    // Keep the portal target alive when Radix unmounts the closed dialog.
    const host = document.createElement('div')
    host.className = 'contents'
    slot.append(host)
    setTerminalHost(host)
  }, [terminalHost])
  const [hash, setHash] = useState(() => location.hash)
  const page = parsePage(hash)
  const [keepBrowserConnected, setKeepBrowserConnected] = useStoredPreference('patool-keep-browser-connected', false)
  const [browserOpened, setBrowserOpened] = useState(page === 'download' && keepBrowserConnected)
  useEffect(() => {
    if (!keepBrowserConnected || page === 'download') setBrowserOpened(keepBrowserConnected)
  }, [keepBrowserConnected, page])
  const uploads = useUploadQueue()
  useEffect(() => {
    const update = () => setHash(location.hash)
    window.addEventListener('hashchange', update)
    window.addEventListener('popstate', update)
    return () => { window.removeEventListener('hashchange', update); window.removeEventListener('popstate', update) }
  }, [])
  const [activeJobs, setActiveJobs] = useState<JobActivity>({})
  useEffect(() => {
    const controller = new AbortController()
    let timer: number
    async function loadActiveJobs() {
      try {
        const response = await fetch('/api/job-history/active', { signal: controller.signal, cache: 'no-store' })
        if (!response.ok) throw new Error()
        const counts: JobActivity = await response.json()
        if (!controller.signal.aborted) setActiveJobs(counts)
      } catch {
        if (!controller.signal.aborted) setActiveJobs({})
      }
      if (!controller.signal.aborted) timer = window.setTimeout(loadActiveJobs, 3000)
    }
    void loadActiveJobs()
    return () => { controller.abort(); clearTimeout(timer) }
  }, [])
  const [data, setData] = useState<Snapshot | null>(null)
  const [error, setError] = useState('')
  const [refreshing, setRefreshing] = useState(false)
  const mounted = useRef(false)
  const main = useRef<HTMLElement>(null)
  const refresh = useCallback(async (signal?: AbortSignal) => {
    setRefreshing(true)
    try {
      const response = await fetch('/api/services', { signal, cache: 'no-store' })
      if (!response.ok) throw new Error('Status layanan belum bisa diambil.')
      const result: Snapshot = await response.json()
      if (!signal?.aborted) { setData(result); setError('') }
    } catch (e) {
      if (!signal?.aborted) setError(e instanceof Error ? e.message : 'Koneksi ke dashboard terputus.')
    } finally { if (!signal?.aborted) setRefreshing(false) }
  }, [])
  useEffect(() => {
    const controller = new AbortController()
    mounted.current = true
    void refresh(controller.signal)
    const timer = window.setInterval(() => { if (mounted.current) void refresh(controller.signal) }, 30000)
    return () => { mounted.current = false; controller.abort(); clearInterval(timer) }
  }, [refresh])
  const all = data?.services ?? []
  const gpuName = document.querySelector<HTMLMetaElement>('meta[name="patool-gpu"]')?.content
  const kiyo = all.find(service => service.id === 'kiyo')
  const selected = page === 'log' ? { name: 'Lihat log' } : page === 'settings' ? settings : navigation.find(item => item.id === page)!
  function status(id?: string) {
    const service = all.find(s => s.id === id)
    if (!service) return <Badge variant="outline" className="status">{id ? 'Memuat…' : 'CLI'}</Badge>
    return <Badge variant="outline" className={service.online ? 'status online' : 'status offline'}>{service.online ? <HugeiconsIcon icon={CheckmarkCircle02Icon} size={13} /> : <HugeiconsIcon icon={CancelCircleIcon} size={13} />}{service.online ? 'Online' : 'Offline'}</Badge>
  }
  return (
    <div className="workspace-shell">
      <aside className="mini-sidebar" onKeyDown={event => {
        if (!(event.target instanceof HTMLAnchorElement) || event.altKey || event.ctrlKey || event.metaKey) return
        if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
          const links = Array.from(event.currentTarget.querySelectorAll('a'))
          const index = links.indexOf(event.target)
          if (index < 0) return
          event.preventDefault()
          links[index + (event.key === 'ArrowUp' ? -1 : 1)]?.focus()
        } else if (event.key === 'ArrowRight' && event.target.getAttribute('aria-current') === 'page') {
          event.preventDefault()
          const target = main.current?.querySelector<HTMLElement>('.file-context-area') ?? main.current
          target?.focus()
        }
      }}>
        <a className="sidebar-logo" href="#home" aria-label="Patool Home"><HugeiconsIcon icon={ClapperboardIcon} size={23} /></a>
        <nav aria-label="Menu utama">{navigation.map(item => {
          const activity = activeJobs[item.id]
          const count = activity?.active ?? 0
          const label = count ? `${item.name} · ${count} job aktif` : item.name
          return <a key={item.id} href={'#' + item.id} aria-label={label} aria-current={page === item.id ? 'page' : undefined}>
            <HugeiconsIcon icon={item.icon} size={20} aria-hidden="true" />
            {count > 0 && <Badge className={activity?.running ? 'nav-job-count nav-job-running' : 'nav-job-count'} aria-hidden="true">{count > 99 ? '99+' : count}</Badge>}
            <span className="nav-label" aria-hidden="true">{label}</span>
          </a>
        })}</nav>
        <nav className="sidebar-theme" aria-label="Pengaturan"><a href="#settings" title="Settings" aria-label="Settings" aria-current={page === 'settings' ? 'page' : undefined}><HugeiconsIcon icon={Settings01Icon} size={20} /><span className="nav-label">Settings</span></a></nav>
      </aside>
      <div className="workspace-body">
        <header className="topbar">
          <div className="page-title"><a href="#home" className="wordmark">patool</a><span className="title-divider" aria-hidden="true">/</span><h1>{selected.name}</h1></div>
          <div className="flex items-center gap-3">
            {gpuName && <Badge variant="outline" title={gpuName}><HugeiconsIcon icon={GpuIcon} aria-hidden="true" />{gpuName}</Badge>}
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button ref={menuTrigger} variant="outline" size="icon-lg" aria-label="Aksi lainnya" title="Aksi lainnya"><HugeiconsIcon icon={MoreVerticalIcon} size={18} aria-hidden="true" /></Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" onCloseAutoFocus={event => { if (terminalOpen) event.preventDefault() }}>
                <DropdownMenuItem onSelect={() => setTerminalOpen(true)}><HugeiconsIcon icon={TerminalIcon} aria-hidden="true" />Terminal</DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem variant="destructive" disabled={loggingOut} onSelect={async () => {
                  setLoggingOut(true)
                  try {
                    await onLogout()
                  } catch (e) {
                    setError(e instanceof Error ? e.message : 'Logout gagal.')
                  } finally {
                    setLoggingOut(false)
                  }
                }}><HugeiconsIcon icon={Logout01Icon} aria-hidden="true" />Logout</DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
          <Dialog.Root open={terminalOpen} onOpenChange={setTerminalOpen}>
            <Dialog.Portal>
              <Dialog.Overlay className="file-dialog-overlay" />
              <Dialog.Content className="fixed inset-y-0 right-0 z-[81] flex w-[min(56rem,90vw)] flex-col gap-4 border-l border-border bg-background p-5 shadow-xl" aria-describedby={undefined} onCloseAutoFocus={event => {
                event.preventDefault()
                menuTrigger.current?.focus()
              }} onEscapeKeyDown={event => {
                if (event.target instanceof HTMLElement && event.target.closest('.xterm')) event.preventDefault()
              }}>
                <div className="flex items-center justify-between">
                  <Dialog.Title className="font-semibold">Terminal server</Dialog.Title>
                  <Dialog.Close asChild><Button variant="ghost" size="icon" aria-label="Tutup terminal"><HugeiconsIcon icon={Cancel01Icon} size={18} aria-hidden="true" /></Button></Dialog.Close>
                </div>
                <div className="contents" ref={attachTerminal} />
              </Dialog.Content>
            </Dialog.Portal>
            {terminalHost && createPortal(
              <Suspense fallback={<p role="status">Memuat terminal…</p>}><HostTerminal open={terminalOpen} /></Suspense>,
              terminalHost,
            )}
          </Dialog.Root>
        </header>
        <main ref={main} tabIndex={-1} aria-label={selected.name}>
          {error && <div className="error" role="alert"><HugeiconsIcon icon={CancelCircleIcon} size={18} /><span>{error}</span><Button variant="ghost" onClick={() => void refresh()} disabled={refreshing}>Coba lagi</Button></div>}
          {page === 'home' && <div className="home-dashboard">
            <section className="home-services" aria-label="Status layanan">
              <div><h2>Status layanan</h2><p>{data ? `Diperbarui ${new Date(data.checkedAt).toLocaleTimeString('id-ID')}` : 'Memuat status layanan…'}</p></div>
              {data && <div className="home-service-counts"><Badge variant="outline" className="status online">{all.filter(service => service.online).length} online</Badge><Badge variant="outline" className={all.some(service => !service.online) ? 'status offline' : 'status'}>{all.filter(service => !service.online).length} offline</Badge></div>}
            </section>
            <section aria-labelledby="home-apps">
              <h2 id="home-apps" className="home-section-heading">Aplikasi</h2>
              <div className="app-grid">{navigation.map(item => {
                if (!('engine' in item)) return null
                const version = 'service' in item ? all.find(service => service.id === item.service)?.version : undefined
                return <a className="app-card" key={item.id} href={'#' + item.id}>
                  <div className="app-card-top">
                    <span className="app-icon"><HugeiconsIcon icon={item.icon} size={20} aria-hidden="true" /></span>
                    {'service' in item ? status(item.service) : <Badge variant="outline" className="status" title="Total ukuran file di Downloads">{data?.downloadsBytes == null ? '—' : downloadBytes(data.downloadsBytes)}</Badge>}
                  </div>
                  <div><h3>{item.name}</h3><p>{item.description}</p></div>
                  <div className="app-card-footer"><span>{item.engine}{version && ` · ${item.id === 'keep' ? version.slice(0, 12) : version}`}</span><HugeiconsIcon icon={ArrowRight01Icon} size={16} aria-hidden="true" /></div>
                </a>
              })}</div>
            </section>
            <div className="home-details">
              <RecentJobs />
              <section className="home-detail" aria-labelledby="home-engines">
                <h2 id="home-engines">Layanan pendukung</h2>
                {all.filter(service => service.internal || service.id === 'subtitles').map(service => <div className="home-engine" key={service.id}>
                  <HugeiconsIcon icon={TranslateIcon} size={18} aria-hidden="true" /><span>{service.name}</span>{status(service.id)}
                </div>)}
                {!data && <p className="home-message">{error ? 'Status belum tersedia.' : 'Memuat layanan…'}</p>}
              </section>
            </div>
          </div>}
          {/* Keep theme synchronization active on every page. */}
          <div hidden={page !== 'settings'}><SettingsPanel active={page === 'settings'} keepBrowserConnected={keepBrowserConnected} onKeepBrowserConnectedChange={setKeepBrowserConnected} /></div>
          {(page === 'download' || (keepBrowserConnected && browserOpened)) && <div hidden={page !== 'download'}><DownloadPanel /></div>}
          {page === 'subtitle' && <SubtitlePanel />}
          {page === 'compress' && <CompressPanel />}
          {page === 'kiyo' && <KiyoPanel workerOnline={kiyo?.online} queueEnabled={kiyo?.queueEnabled === true} />}
          {page === 'keep' && <KiyoPanel key="keep" restore workerOnline={all.find(service => service.id === 'restore')?.online} />}
          {page === 'log' && <JobLogPage key={hash} query={hash.split('?')[1] ?? ''} />}
          {page === 'files' && <FileExplorer enqueueUpload={uploads.enqueue} uploadRevision={uploads.revision} />}
        </main>
        <ServerFooter />
      </div>
      <UploadQueue {...uploads} />
      <noscript>Aktifkan JavaScript untuk melihat aplikasi.</noscript>
    </div>
  )
}
