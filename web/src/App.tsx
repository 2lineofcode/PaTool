import { Fragment, lazy, Suspense, useCallback, useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { Dialog } from 'radix-ui'
import { HugeiconsIcon } from '@hugeicons/react'
import { Home01Icon, Video01Icon, SubtitleIcon, CancelCircleIcon, ChromeIcon, FolderOpenIcon, Layers01Icon, Layers02Icon, Logout01Icon, Settings01Icon, ClapperboardIcon, TerminalIcon, Cancel01Icon, UserCircleIcon, MoreVerticalIcon, CheckListIcon, PaintBoardIcon, Key01Icon, GitBranchIcon } from '@hugeicons/core-free-icons'
import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { WorkflowDetailSkeleton, WorkflowListSkeleton } from '@/components/workflow-loading'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { DropdownMenu, DropdownMenuTrigger, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuSub, DropdownMenuSubTrigger, DropdownMenuSubContent, DropdownMenuPortal, DropdownMenuCheckboxItem } from '@/components/ui/dropdown-menu'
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
import { HomeDashboard } from '@/components/home-dashboard'
import { TodoPanel } from '@/components/todo-panel'
import { GpuDialog } from '@/components/gpu-dialog'
import { PasswordDialog } from '@/components/password-dialog'
import { ThemeMenuItems } from '@/components/theme-switch'
import { useTheme } from '@/lib/use-theme'
import type { JobActivity } from '@/components/home-dashboard'
import { parsePage } from '@/lib/navigation'

const WorkflowPage = lazy(() => import('@/components/workflow-page'))
const HostTerminal = lazy(() => import('@/components/host-terminal'))

type Service = { id: string; name: string; online: boolean; version?: string; queueEnabled?: boolean }
type Snapshot = { services: Service[]; checkedAt: string; downloadsBytes: number | null }
const settings = { id: 'settings', name: 'Settings', icon: Settings01Icon } as const
const processingNavigation = [
  { id: 'subtitle', name: 'Subtitle', icon: SubtitleIcon },
  { id: 'compress', name: 'Compress', icon: Layers01Icon },
  { id: 'kiyo', name: 'Kiyo / LTX', icon: Video01Icon },
  { id: 'keep', name: 'Restorasi wajah', icon: UserCircleIcon },
] as const
const navigation = [
  { id: 'home', name: 'Home', icon: Home01Icon },
  { id: 'download', name: 'Browser', icon: ChromeIcon },
  { id: 'workflow', name: 'Pipeline', icon: GitBranchIcon },
  { id: 'process', name: 'Proses', icon: Layers02Icon },
  { id: 'files', name: 'Files', icon: FolderOpenIcon },
] as const


export default function App({ onLogout }: { onLogout: () => Promise<void> }) {
  const [loggingOut, setLoggingOut] = useState(false)
  const [theme, setTheme] = useTheme()
  const [passwordOpen, setPasswordOpen] = useState(false)
  const menuTrigger = useRef<HTMLButtonElement>(null)
  function restoreMenuFocus(event: Event) {
    event.preventDefault()
    menuTrigger.current?.focus()
  }
  const [drawer, setDrawer] = useState<'terminal' | 'todo' | null>(null)
  const [todoBusy, setTodoBusy] = useState(false)
  const terminalOpen = drawer === 'terminal'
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
  const [workflowTitle, setWorkflowTitle] = useState<{ hash: string; name: string }>()
  const page = parsePage(hash)
  const workflowName = page === 'workflow' && workflowTitle?.hash === hash ? workflowTitle.name : undefined
  const updateWorkflowTitle = useCallback((name: string) => setWorkflowTitle({ hash, name }), [hash])
  useEffect(() => {
    if (window.matchMedia('(max-width: 800px), (max-width: 950px) and (max-height: 520px) and (hover: none)').matches) window.scrollTo(0, 0)
  }, [page])
  const [keepBrowserConnected, setKeepBrowserConnected] = useStoredPreference('patool-keep-browser-connected', true)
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
  const [activeJobs, setActiveJobs] = useState<JobActivity | null>()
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
        if (!controller.signal.aborted) setActiveJobs(null)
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
  const processPage = processingNavigation.find(item => item.id === page)
  const processCount = processingNavigation.reduce((total, item) => total + (activeJobs?.[item.id]?.active ?? 0), 0)
  const processRunning = processingNavigation.some(item => (activeJobs?.[item.id]?.running ?? 0) > 0)
  const selected = page === 'log' ? { name: 'Lihat log' } : page === 'settings' ? settings : processPage ?? navigation.find(item => item.id === page)!
  return (
    <div className="workspace-shell">
      <aside className="mini-sidebar" onKeyDownCapture={event => {
        if (!(event.target instanceof HTMLElement) || !event.currentTarget.contains(event.target) || event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey) return
        if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
          if (event.target.matches('.sidebar-process-trigger[aria-expanded="true"]')) return
          const links = Array.from(event.currentTarget.querySelectorAll<HTMLElement>('a, .sidebar-process-trigger'))
          const index = links.indexOf(event.target)
          if (index < 0) return
          event.preventDefault()
          links[index + (event.key === 'ArrowUp' ? -1 : 1)]?.focus()
        } else if (event.key === 'ArrowRight' && event.target.matches('[aria-current="page"], .sidebar-process-trigger[data-active]')) {
          event.preventDefault()
          const target = main.current?.querySelector<HTMLElement>('.file-context-area') ?? main.current
          target?.focus()
        }
      }}>
        <a className="sidebar-logo" href="#home" aria-label="Patool Home"><HugeiconsIcon icon={ClapperboardIcon} size={23} /></a>
        <nav aria-label="Menu utama">{navigation.map(item => {
          if (item.id === 'process') {
            const label = processCount ? `Proses · ${processCount} job aktif` : item.name
            return <DropdownMenu key={item.id} modal={false}>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" className="sidebar-process-trigger" aria-label={label} data-active={!!processPage || undefined}>
                  <HugeiconsIcon icon={item.icon} className="size-5" aria-hidden="true" />
                  {processCount > 0 && <Badge className={processRunning ? 'nav-job-count nav-job-running' : 'nav-job-count'} aria-hidden="true">{processCount > 99 ? '99+' : processCount}</Badge>}
                  <span className="nav-label" aria-hidden="true">{label}</span>
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent side="right" align="start" sideOffset={8} className="min-w-44">
                {processingNavigation.map((process, index) => {
                  const running = activeJobs?.[process.id]?.running ?? 0
                  return <Fragment key={process.id}>
                    {index > 0 && <DropdownMenuSeparator />}
                    <DropdownMenuItem asChild textValue={process.name}>
                      <a href={`#${process.id}`} aria-current={page === process.id ? 'page' : undefined}
                        aria-label={running > 0 ? `${process.name} · ${running} job berjalan` : undefined}>
                        <HugeiconsIcon icon={process.icon} aria-hidden="true" />{process.name}
                        {running > 0 && <Badge variant="secondary" className="ml-auto bg-(--positive-soft) text-(--positive)! tabular-nums" aria-hidden="true">
                          {running > 99 ? '99+' : running}
                        </Badge>}
                      </a>
                    </DropdownMenuItem>
                  </Fragment>
                })}
              </DropdownMenuContent>
            </DropdownMenu>
          }
          const activity = activeJobs?.[item.id]
          const count = activity?.active ?? 0
          const label = count ? `${item.name} · ${count} ${item.id === 'workflow' ? 'pipeline berjalan' : 'job aktif'}` : item.name
          return <a key={item.id} href={item.id === 'workflow' ? '#pipeline' : '#' + item.id} aria-label={label} aria-current={page === item.id ? 'page' : undefined}>
            <HugeiconsIcon icon={item.icon} size={20} aria-hidden="true" />
            {count > 0 && <Badge className={activity?.running ? 'nav-job-count nav-job-running' : 'nav-job-count'} aria-hidden="true">{count > 99 ? '99+' : count}</Badge>}
            <span className="nav-label" aria-hidden="true">{label}</span>
          </a>
        })}</nav>
        <nav className="sidebar-theme" aria-label="Pengaturan"><a href="#settings" title="Settings" aria-label="Settings" aria-current={page === 'settings' ? 'page' : undefined}><HugeiconsIcon icon={Settings01Icon} size={20} /><span className="nav-label">Settings</span></a></nav>
      </aside>
      <div className="workspace-body">
        <header className="topbar">
          <nav className={workflowName ? 'page-title workflow-breadcrumb' : 'page-title'} aria-label="Breadcrumb">
            <a href="#home" className="wordmark">patool</a><span className="title-divider" aria-hidden="true">/</span>
            {workflowName ? <>
              <a href="#pipeline" className="workflow-breadcrumb-link">Pipeline</a>
              <span className="title-divider workflow-breadcrumb-divider" aria-hidden="true">/</span>
              <h1 title={workflowName} aria-current="page">{workflowName}</h1>
            </> : <h1 aria-current="page">{selected.name}</h1>}
          </nav>
          <div className="topbar-actions flex items-center gap-3">
            {gpuName && <GpuDialog name={gpuName} />}
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button ref={menuTrigger} variant="outline" size="icon-lg" aria-label="Aksi lainnya" title="Aksi lainnya"><HugeiconsIcon icon={MoreVerticalIcon} size={18} aria-hidden="true" /></Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end" className="min-w-40" onCloseAutoFocus={event => { if (drawer || passwordOpen) event.preventDefault() }}>
                <DropdownMenuItem onSelect={() => setDrawer('todo')}><HugeiconsIcon icon={CheckListIcon} aria-hidden="true" />TODO</DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuSub>
                  <DropdownMenuSubTrigger><HugeiconsIcon icon={PaintBoardIcon} aria-hidden="true" />Tema</DropdownMenuSubTrigger>
                  <DropdownMenuPortal>
                    <DropdownMenuSubContent><ThemeMenuItems theme={theme} onThemeChange={setTheme} /></DropdownMenuSubContent>
                  </DropdownMenuPortal>
                </DropdownMenuSub>
                <DropdownMenuSeparator />
                <DropdownMenuCheckboxItem checked={keepBrowserConnected} onCheckedChange={setKeepBrowserConnected}>
                  <HugeiconsIcon icon={ChromeIcon} aria-hidden="true" />Keep Browser
                </DropdownMenuCheckboxItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem onSelect={() => setPasswordOpen(true)}><HugeiconsIcon icon={Key01Icon} aria-hidden="true" />Ganti Password</DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem onSelect={() => setDrawer('terminal')}><HugeiconsIcon icon={TerminalIcon} aria-hidden="true" />Terminal</DropdownMenuItem>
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
          <PasswordDialog open={passwordOpen} onClose={() => setPasswordOpen(false)} onCloseAutoFocus={restoreMenuFocus} />
          <Dialog.Root open={drawer !== null} onOpenChange={open => { if (!open && (drawer !== 'todo' || !todoBusy)) setDrawer(null) }}>
            <Dialog.Portal>
              <Dialog.Overlay className="file-dialog-overlay" />
              <Dialog.Content className={`workspace-drawer fixed inset-y-0 right-0 z-[81] flex flex-col gap-4 border-l border-border bg-background p-5 shadow-xl ${terminalOpen ? 'w-[min(56rem,90vw)]' : 'w-[min(32rem,90vw)]'}`} aria-describedby={undefined} onCloseAutoFocus={restoreMenuFocus} onEscapeKeyDown={event => {
                if (event.target instanceof HTMLElement && event.target.closest('.xterm')) event.preventDefault()
              }}>
                <div className="flex items-center justify-between">
                  <Dialog.Title className="font-semibold">{terminalOpen ? 'Terminal server' : 'TODO'}</Dialog.Title>
                  <Dialog.Close asChild><Button variant="ghost" size="icon" disabled={drawer === 'todo' && todoBusy} aria-label={terminalOpen ? 'Tutup terminal' : 'Tutup TODO'}><HugeiconsIcon icon={Cancel01Icon} size={18} aria-hidden="true" /></Button></Dialog.Close>
                </div>
                {terminalOpen ? <div className="contents" ref={attachTerminal} /> : <TodoPanel busy={todoBusy} setBusy={setTodoBusy} />}
              </Dialog.Content>
            </Dialog.Portal>
            {terminalHost && createPortal(
              <Suspense fallback={<LoadingSkeleton label="Memuat terminal…" className="contents">
                <Skeleton className="h-3 w-40" /><Skeleton className="min-h-0 flex-1" />
              </LoadingSkeleton>}><HostTerminal open={terminalOpen} /></Suspense>,
              terminalHost,
            )}
          </Dialog.Root>
        </header>
        <main ref={main} tabIndex={-1} aria-label={selected.name}>
          {error && <div className="error" role="alert"><HugeiconsIcon icon={CancelCircleIcon} size={18} /><span>{error}</span><Button variant="ghost" onClick={() => void refresh()} disabled={refreshing}>Coba lagi</Button></div>}
          {page === 'home' && <HomeDashboard activity={activeJobs} services={data?.services} checkedAt={data?.checkedAt} downloadsBytes={data?.downloadsBytes} serviceError={!!error} />}
          {page === 'settings' && <SettingsPanel />}
          {(page === 'download' || (keepBrowserConnected && browserOpened)) && <div hidden={page !== 'download'}><DownloadPanel /></div>}
          {page === 'subtitle' && <SubtitlePanel />}
          {page === 'compress' && <CompressPanel />}
          {page === 'kiyo' && <KiyoPanel workerOnline={kiyo?.online} queueEnabled={kiyo?.queueEnabled === true} />}
          {page === 'keep' && <KiyoPanel key="keep" restore workerOnline={all.find(service => service.id === 'restore')?.online} />}
          {page === 'log' && <JobLogPage key={hash} query={hash.split('?')[1] ?? ''} />}
          {page === 'workflow' && <Suspense fallback={hash.includes('?') ? <WorkflowDetailSkeleton /> : <>
            <h2 className="mb-4 text-xl font-semibold">Daftar pipeline</h2>
            <WorkflowListSkeleton />
          </>}>
            <WorkflowPage key={hash} query={hash.split('?')[1] ?? ''} onNameChange={updateWorkflowTitle} />
          </Suspense>}
          {page === 'files' && <FileExplorer enqueueUpload={uploads.enqueue} uploadRevision={uploads.revision} />}
        </main>
        <ServerFooter />
      </div>
      <UploadQueue {...uploads} />
      <noscript>Aktifkan JavaScript untuk melihat aplikasi.</noscript>
    </div>
  )
}
