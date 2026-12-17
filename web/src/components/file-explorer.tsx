import { fileTotalSize } from '@/lib/downloads'
import { LoadingLines, LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { ComparisonLoading, VideoLoading } from '@/components/media-loading'
import { lazy, Suspense, useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { CSSProperties, ReactNode, MouseEvent, KeyboardEvent, DragEvent, PointerEvent } from 'react'
import { ContextMenu, Dialog } from 'radix-ui'
import { HugeiconsIcon } from '@hugeicons/react'
import { FolderOpenIcon, File01Icon, Download04Icon, RefreshIcon, GridViewIcon, ListViewIcon, Layout3ColumnIcon, FolderLibraryIcon, InformationCircleIcon, Edit02Icon, Delete02Icon, ArrowRight01Icon, ArrowDown01Icon, Cancel01Icon, SubtitleIcon, Video01Icon, Layers01Icon, PlayIcon, Search01Icon, ScissorsIcon, ClipboardPasteIcon, Upload04Icon } from '@hugeicons/core-free-icons'
import { FileCleanup } from '@/components/file-cleanup'
import { CheckmarkCircle02Icon, FileCodeIcon, FileSpreadsheetIcon, FileTextIcon, FileZipIcon, FolderAddIcon, GitBranchIcon, Image01Icon, Loading03Icon, MusicNote01Icon, Pdf01Icon } from '@hugeicons/core-free-icons'
import { navigate } from '@/lib/navigation'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { isSubtitleMedia } from '@/lib/subtitle-jobs'
import { isCompressVideo } from '@/lib/compression'
import { videoType } from '@/lib/subtitles'
import { MediaMetadata } from '@/components/media-metadata'
import { FileTrash } from '@/components/file-trash'
import { SubtitleViewer } from '@/components/subtitle-viewer'
import { FileWorkflowForm } from '@/components/workflow-preset-select'
import { Input } from '@/components/ui/input'
import { fileKind, fileShortcut, isRestorePhoto, matchesFile, selectFiles, topLevelPaths, parseFileView, pathsToMove } from '@/lib/file-selection'
import type { FileFilter, FileView } from '@/lib/file-selection'

const VideoPreview = lazy(() => import('@/components/video-preview').then(module => ({ default: module.VideoPreview })))
const VideoComparison = lazy(() => import('@/components/video-comparison').then(module => ({ default: module.VideoComparison })))

const fileIcons = {
  folder: FolderOpenIcon,
  video: Video01Icon,
  audio: MusicNote01Icon,
  subtitle: SubtitleIcon,
  image: Image01Icon,
  pdf: Pdf01Icon,
  document: FileTextIcon,
  spreadsheet: FileSpreadsheetIcon,
  archive: FileZipIcon,
  code: FileCodeIcon,
  other: File01Icon,
}

type Entry = { name: string; directory: boolean; size: number; modified: string; progress?: 'partial' | 'complete' }
type Item = Entry & { path: string }
type ActionResult = { completed: string[]; failed: Record<string, string> }
type FileAction = 'rename' | 'delete' | 'mkdir' | 'move' | 'remux' | 'embed-subtitle' | 'wrap-video'
const moveType = 'application/x-patool-move'
const currentFolder = () => {
  const path = new URLSearchParams(location.search).get('folder')
  return path === '.' ? '' : path ?? ''
}
const query = (path: string) => new URLSearchParams({ path: path || '.' }).toString()
const folderLabel = (path: string) => path ? `Downloads/${path}` : 'Downloads'
const fileRows = (scope?: Element | null) => Array.from(scope?.querySelectorAll<HTMLElement>('[data-file-item]') ?? [])
type Point = { x: number; y: number }
type Marquee = { pointer: number; start: Point; end: Point; initial: string[]; additive: boolean; moved: boolean }
function dropFolder(target: EventTarget | null) {
  return target instanceof Element ? target.closest<HTMLElement>('[data-drop-folder]')?.dataset.dropFolder : undefined
}
async function fileAction(action: FileAction, paths: string[], details?: { name: string } | { destination: string } | { overwrite: true }): Promise<ActionResult> {
  const response = await fetch('/api/files/action', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ action, paths, ...details }) })
  if (action === 'embed-subtitle' && response.status === 400) throw new Error((await response.text()).trim())
  if (!response.ok) throw new Error(`Operasi gagal (${response.status}). Refresh lalu coba lagi.`)
  return response.json()
}
function failureMessage(result: ActionResult) {
  return Object.entries(result.failed).map(([path, reason]) => `${path}: ${reason}`).join('\n')
}
function size(bytes: number) {
  if (bytes < 1024) return `${bytes} B`
  const units = ['KiB', 'MiB', 'GiB', 'TiB']
  let value = bytes / 1024, index = 0
  while (value >= 1024 && index < units.length - 1) { value /= 1024; index++ }
  return `${value.toFixed(1)} ${units[index]}`
}
function ImagePreview({ item }: { item: Item }) {
  const [failed, setFailed] = useState(false)
  const path = query(item.path)
  if (failed) return <div className="grid justify-items-start gap-3">
    <p role="alert" className="text-sm text-muted-foreground">Gambar tidak bisa ditampilkan di browser ini.</p>
    <Button variant="outline" asChild><a href={`/api/files/download?${path}`}>Download gambar</a></Button>
  </div>
  return <img className="file-image-preview" src={`/api/files/stream?${path}`} alt={item.name} onError={() => setFailed(true)} />
}
function FileDetails({ item }: { item: Item }) {
  const kind = fileKind(item)
  const extension = /\.([^.]+)$/.exec(item.name)?.[1].toUpperCase()
  return <>
    <header className="file-details-heading">
      <span className="file-details-icon" aria-hidden="true">
        <HugeiconsIcon icon={fileIcons[kind]} className="file-type-icon" data-kind={kind} size={17} />
      </span>
      <div className="min-w-0">
        <h2>{item.name}</h2>
        {item.directory ? <p>Folder</p>
          : <Badge variant="secondary" className="mt-1.5">{[extension, size(item.size)].filter(Boolean).join(' · ')}</Badge>}
      </div>
    </header>
    {(kind === 'video' || kind === 'audio') && <MediaMetadata path={item.path} fileDetails />}
  </>
}
function previewMode(item: Item) {
  if (fileKind(item) === 'image') return 'image'
  if (videoType(item.name)) return 'video'
  if (/\.(srt|vtt)$/i.test(item.name)) return 'subtitle'
  return 'text'
}

function FileLoading({ label, count = 6, compact = false, grid = false }: { label: string; count?: number; compact?: boolean; grid?: boolean }) {
  return <LoadingSkeleton label={label} className={grid ? 'view-grid' : undefined}>
    {Array.from({ length: count }, (_, index) => <div key={index} className={compact ? 'flex h-8 items-center gap-2 px-2' : 'file-item'}>
      <div className={grid ? 'file-primary items-center' : 'flex min-w-0 items-center gap-2'}>
        <Skeleton className={grid ? 'size-10' : 'size-4 shrink-0'} />
        <Skeleton className="h-3 w-1/2" />
      </div>
      {!compact && <Skeleton className="h-3 w-12" />}
      {!compact && !grid && <Skeleton className="file-date h-3 w-24" />}
    </div>)}
  </LoadingSkeleton>
}

function TextPreview({ path }: { path: string }) {
  const [preview, setPreview] = useState<{ text: string; truncated: boolean }>()
  const [error, setError] = useState('')
  useEffect(() => {
    const controller = new AbortController()
    fetch(`/api/files/text?${query(path)}`, { signal: controller.signal, cache: 'no-store' })
      .then(async response => {
        if (response.status === 415) throw new Error('Preview teks tidak tersedia untuk file ini.')
        if (!response.ok) throw new Error('File tidak bisa dibuka.')
        const data = await response.json()
        if (!controller.signal.aborted) setPreview(data)
      })
      .catch(error => { if (!controller.signal.aborted) setError(error.message) })
    return () => controller.abort()
  }, [path])
  if (error) return <div className="grid justify-items-start gap-3">
    <p role="status" className="text-sm text-muted-foreground">{error}</p>
    <Button variant="outline" asChild><a href={`/api/files/download?${query(path)}`}>Download file</a></Button>
  </div>
  if (!preview) return <LoadingLines label="Memuat preview…" count={6} className="rounded-md border p-4" />
  if (!preview.text) return <p className="text-sm text-muted-foreground">File kosong.</p>
  return <>
    <pre className="file-text-preview" tabIndex={0} aria-label="Isi file">{preview.text}</pre>
    {preview.truncated && <p className="mt-3 text-sm text-muted-foreground">Menampilkan hingga 256 KiB pertama.</p>}
  </>
}
async function list(path: string, signal?: AbortSignal, search = ''): Promise<Item[]> {
  const response = await fetch(`/api/files?${query(path)}${search.trim() ? `&search=${encodeURIComponent(search.trim())}` : ''}`, { signal, cache: 'no-store' })
  if (!response.ok) throw new Error(search.trim() ? await response.text() : 'Folder tidak bisa dibuka. Periksa izin atau refresh.')
  const entries: (Entry & { path?: string })[] = await response.json()
  return entries.map(entry => ({ ...entry, path: entry.path ?? [path, entry.name].filter(Boolean).join('/') }))
}
function TreeNode({ item, depth, render, search, filter, revision }: { item: Item; depth: number; search: string; filter: FileFilter; revision: number; render: (item: Item, depth: number, expand?: ReactNode) => ReactNode }) {
  const [expanded, setExpanded] = useState(false)
  const [children, setChildren] = useState<Item[] | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    if (!expanded) return
    const controller = new AbortController()
    setError('')
    list(item.path, controller.signal).then(result => { if (!controller.signal.aborted) setChildren(result) }).catch(() => { if (!controller.signal.aborted) setError('Folder tidak bisa dibaca.') })
    return () => controller.abort()
  }, [expanded, item.path, revision])
  const expand = item.directory ? <button type="button" className="tree-expander" aria-label={`${expanded ? 'Tutup' : 'Perluas'} ${item.name}`} aria-expanded={expanded} onClick={event => { event.stopPropagation(); setExpanded(value => !value) }}><HugeiconsIcon icon={expanded ? ArrowDown01Icon : ArrowRight01Icon} size={16} /></button> : <span className="tree-spacer" />
  const visible = children?.filter(child => matchesFile(child, search, filter))
  return <>{render(item, depth, expand)}{expanded && <div className="tree-children">{error ? <span className="tree-message" role="alert">{error}</span> : !visible ? <FileLoading label="Memuat folder…" count={3} compact /> : visible.length === 0 ? <span className="tree-message">Tidak ada item.</span> : visible.map(child => <TreeNode key={child.path} item={child} depth={depth + 1} render={render} search={search} filter={filter} revision={revision} />)}</div>}</>
}

const minColumnWidth = 220
const maxColumnWidth = 1000

function FileColumn({ path, revision, entries, children }: { path: string; revision: number; entries?: Item[] | null; children: (items: Item[] | null, error: string, folderSizes: Record<string, number>) => ReactNode }) {
  const [items, setItems] = useState<Item[] | null>(null)
  const [folderSizes, setFolderSizes] = useState<Record<string, number>>({})
  const [error, setError] = useState('')
  const [width, setWidth] = useState<number>()
  const column = useRef<HTMLDivElement>(null)
  const manuallyResized = useRef(false)
  const resize = useRef<{ startX: number; startWidth: number } | null>(null)
  function resizeTo(next: number) {
    setWidth(Math.min(maxColumnWidth, Math.max(minColumnWidth, Math.round(next))))
  }
  function fitColumn() {
    const pane = column.current
    if (!pane) return
    pane.classList.add('file-column-measuring')
    let required = (pane.querySelector<HTMLElement>('.file-column-heading')?.offsetWidth ?? 0) + 1
    for (const row of pane.querySelectorAll<HTMLElement>('.file-item')) {
      const content = row.querySelector<HTMLElement>('.file-primary')
      if (!content) continue
      const { paddingLeft, paddingRight } = getComputedStyle(row)
      const inset = pane.offsetWidth - row.offsetWidth + parseFloat(paddingLeft) + parseFloat(paddingRight)
      required = Math.max(required, content.offsetWidth + inset)
    }
    pane.classList.remove('file-column-measuring')
    resizeTo(Math.ceil(required) + 8)
  }
  const visibleItems = entries ?? items
  useLayoutEffect(() => {
    if (!manuallyResized.current && visibleItems !== null) fitColumn()
  }, [visibleItems, children])
  useEffect(() => {
    if (entries !== undefined) {
      if (entries !== null) setItems(entries)
      return
    }
    const controller = new AbortController()
    list(path, controller.signal).then(result => {
      if (!controller.signal.aborted) { setItems(result); setError('') }
    }).catch(error => {
      if (!controller.signal.aborted) setError(error.message)
    })
    return () => controller.abort()
  }, [path, revision, entries])
  useEffect(() => {
    const controller = new AbortController()
    fetch(`/api/files/folder-sizes?${query(path)}`, { signal: controller.signal, cache: 'no-store' })
      .then(async response => response.ok ? await response.json() as Record<string, number> : {})
      .then(sizes => { if (!controller.signal.aborted) setFolderSizes(sizes) })
      .catch(() => { if (!controller.signal.aborted) setFolderSizes({}) })
    return () => controller.abort()
  }, [path, revision])
  return <div className="file-column" data-folder={path} data-current={entries !== undefined || undefined} ref={column} style={{ flexBasis: width }}>
    {children(visibleItems, entries === undefined ? error : '', folderSizes)}
    <div className="file-column-resize" role="separator" aria-orientation="vertical" aria-label={`Lebar kolom ${folderLabel(path)}`} aria-valuemin={minColumnWidth} aria-valuemax={maxColumnWidth} aria-valuenow={width ?? 340} tabIndex={0}
      title="Klik dua kali untuk menyesuaikan lebar kolom" onDoubleClick={fitColumn}
      onPointerDown={event => {
        if (event.button !== 0 || !column.current) return
        event.preventDefault()
        resize.current = { startX: event.clientX, startWidth: column.current.offsetWidth }
        event.currentTarget.setPointerCapture(event.pointerId)
      }}
      onPointerMove={event => {
        if (resize.current && event.currentTarget.hasPointerCapture(event.pointerId)) {
          manuallyResized.current = true
          resizeTo(resize.current.startWidth + event.clientX - resize.current.startX)
        }
      }}
      onLostPointerCapture={() => { resize.current = null }}
      onKeyDown={event => {
        if (event.key === 'Enter') { event.preventDefault(); fitColumn(); return }
        if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
        event.preventDefault()
        manuallyResized.current = true
        if (column.current) resizeTo(column.current.offsetWidth + (event.key === 'ArrowLeft' ? -24 : 24))
      }} />
  </div>
}

type FileTotals = { downloadsBytes: number | null; cleanupBytes: number | null; trashBytes: number | null }

export function FileExplorer({ enqueueUpload, uploadRevision }: { enqueueUpload: (files: File[], folder: string) => void; uploadRevision: number }) {
  const [folder, setFolder] = useState(currentFolder)
  const [entries, setEntries] = useState<Item[] | null>(null)
  const [error, setError] = useState('')
  const [revision, setRevision] = useState(0)
  const [view, setView] = useState<FileView>(() => { try { return parseFileView(localStorage.getItem('patool-file-view')) } catch { return 'list' } })
  const [search, setSearch] = useState('')
  const [filter, setFilter] = useState<FileFilter>('all')
  const [dragging, setDragging] = useState(false)
  const dragDepth = useRef(0)
  const [selected, setSelected] = useState<string[]>([])
  const [selectionBox, setSelectionBox] = useState<CSSProperties>()
  const marquee = useRef<Marquee | null>(null)
  const [cutPaths, setCutPaths] = useState<string[]>([])
  const [dragPaths, setDragPaths] = useState<string[]>([])
  const [dropTarget, setDropTarget] = useState<string>()
  const [fileModal, setModal] = useState<'info' | 'rename' | 'delete' | 'mkdir' | 'trash' | ReturnType<typeof previewMode> | 'media-info' | 'preview-copy' | 'embed-subtitle' | 'workflow' | null>(null)
  const [comparisonFiles, setComparisonFiles] = useState<[Item, Item] | null>(null)
  const modal = comparisonFiles ? 'compare' : fileModal
  const isFilePreview = modal === 'video' || modal === 'image' || modal === 'subtitle' || modal === 'text'
  const [name, setName] = useState('')
  const [overwriteVideo, setOverwriteVideo] = useState(true)
  const [busy, setBusy] = useState(false)
  const [workflowSources, setWorkflowSources] = useState<string[]>([])
  const [actionError, setActionError] = useState('')
  const [statusMessage, setStatusMessage] = useState('')
  const uploadInput = useRef<HTMLInputElement>(null)
  const revealFile = useRef(new URLSearchParams(location.search).get('select') ?? '')
  const anchor = useRef('')
  const container = useRef<HTMLDivElement>(null)
  const fileArea = useRef<HTMLDivElement>(null)
  const keyboardFolderFocus = useRef<{ folder: string; item?: string } | null>(null)
  const keyboardColumnFolder = useRef<string | null>(null)
  const dialogTrigger = useRef<HTMLElement | null>(null)
  const cancelTrash = useRef<HTMLButtonElement>(null)
  const confirmTrash = useRef<HTMLButtonElement>(null)
  const columns = view === 'columns' && !search.trim()
  useEffect(() => {
    const pane = container.current
    if (!columns || !pane) return
    if (keyboardColumnFolder.current !== folder) {
      pane.scrollLeft = pane.scrollWidth
      return
    }
    const child = pane.querySelector('.file-column[data-current]')
    const parent = child?.previousElementSibling
    if (!child || !parent) return
    const viewport = pane.getBoundingClientRect()
    const overflow = child.getBoundingClientRect().right - viewport.right
    const available = parent.getBoundingClientRect().left - viewport.left
    pane.scrollLeft += Math.max(0, Math.min(overflow, available))
  }, [columns, folder])
  const known = useRef(new Map<string, Item>())
  const listed = useRef({ folder, search, revision })
  const listingRevision = revision + uploadRevision
  const [totals, setTotals] = useState<FileTotals>()
  useEffect(() => {
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout>
    async function refresh() {
      try {
        const response = await fetch('/api/files/totals', { signal: controller.signal, cache: 'no-store' })
        if (!response.ok) throw new Error('Total file gagal dimuat.')
        const result = await response.json() as FileTotals
        if (!controller.signal.aborted) setTotals(result)
      } catch {
        if (!controller.signal.aborted) setTotals(undefined)
      } finally {
        if (!controller.signal.aborted) timer = setTimeout(refresh, 30_000)
      }
    }
    void refresh()
    return () => { controller.abort(); clearTimeout(timer) }
  }, [listingRevision])
  const chosen = selected.map(path => known.current.get(path)).filter((item): item is Item => !!item)
  const detailsItem = columns && selected.length === 1 ? chosen[0] : undefined
  const canCompare = selected.length === 2 && chosen.length === 2 && chosen.every(item => !item.directory && videoType(item.name))
  const muxVideos = chosen.filter(item => !item.directory && /\.(mp4|mkv)$/i.test(item.name))
  const muxSubtitles = chosen.filter(item => !item.directory && /\.srt$/i.test(item.name))
  const canEmbed = muxVideos.length === 1 && muxSubtitles.length > 0 && selected.length === muxSubtitles.length + 1
  const infoMode = selected.length === 1 && chosen[0] && !chosen[0].directory && isCompressVideo(chosen[0].name) ? 'media-info' : 'info'
  const chosenPreview = chosen.length === 1 && !chosen[0].directory ? previewMode(chosen[0]) : null
  const previewSource = selected.length === 1 && chosen[0] && fileKind(chosen[0]) === 'video' ? chosen[0] : undefined
  const canProcessVideo = chosen.length === 1 && !chosen[0].directory && isCompressVideo(chosen[0].name)
  const canCreateBatch = selected.length > 1 && chosen.length === selected.length &&
    chosen.every(item => !item.directory && isCompressVideo(item.name))
  useEffect(() => {
    const pop = () => {
      const path = currentFolder()
      if (path !== listed.current.folder) { setEntries(null); setError('') }
      setFolder(path); setSearch(''); setSelected([]); anchor.current = ''
      setComparisonFiles(null)
    }
    window.addEventListener('popstate', pop)
    return () => window.removeEventListener('popstate', pop)
  }, [])
  useEffect(() => {
    const controller = new AbortController()
    if (listed.current.folder !== folder || listed.current.search !== search) {
      setEntries(null)
    }
    if (keyboardColumnFolder.current !== folder && (listed.current.folder !== folder || listed.current.search !== search || listed.current.revision !== revision)) {
      setSelected([]); anchor.current = ''; known.current.clear()
    }
    keyboardColumnFolder.current = null
    listed.current = { folder, search, revision }
    setError('')
    const timer = setTimeout(() => {
      list(folder, controller.signal, search).then(result => {
        if (controller.signal.aborted) return
        setEntries(result)
        const target = revealFile.current
        if (target) {
          const item = result.find(item => item.path === target)
          if (item) { known.current.set(target, item); setSelected([target]); anchor.current = target }
          else { setActionError('File yang dituju tidak ditemukan di folder ini.'); revealFile.current = '' }
        }
      }).catch(e => { if (!controller.signal.aborted) { setError(e.message); setEntries([]) } })
    }, search.trim() ? 300 : 0)
    return () => { clearTimeout(timer); controller.abort() }
  }, [folder, revision, search, uploadRevision])
  useEffect(() => {
    const target = revealFile.current
    if (!entries || !target) return
    const node = Array.from(container.current?.querySelectorAll<HTMLElement>('[data-file-item]') ?? []).find(node => node.dataset.fileItem === target)
    if (!node) return
    node.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    node.focus({ preventScroll: true })
    revealFile.current = ''
    const url = new URL(location.href)
    url.searchParams.delete('select')
    history.replaceState(null, '', url)
  }, [entries, columns])
  useEffect(() => {
    const pending = keyboardFolderFocus.current
    if (!entries || !pending || pending.folder !== folder) return
    keyboardFolderFocus.current = null
    if (document.activeElement !== fileArea.current) return
    const rows = fileRows(columns ? container.current?.querySelector('.file-column[data-current]') : container.current)
    const row = rows.find(row => row.dataset.fileItem === pending.item) ?? rows[0]
    const path = row?.dataset.fileItem
    if (!row || !path) return
    row.focus()
    row.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    setSelected([path])
    anchor.current = path
  }, [entries, columns, folder])
  function open(path: string, keepSelected?: string) {
    const url = new URL(location.href)
    revealFile.current = ''
    keyboardFolderFocus.current = null
    keyboardColumnFolder.current = keepSelected ? path : null
    url.searchParams.delete('select')
    if (path) url.searchParams.set('folder', path); else url.searchParams.delete('folder')
    if (keepSelected) history.replaceState(null, '', url)
    else history.pushState(null, '', url)
    if (path !== folder) { setEntries(null); setError('') }
    setFolder(path); setSearch(''); setSelected(keepSelected ? [keepSelected] : []); anchor.current = keepSelected ?? ''
    if (path === folder) setRevision(value => value + 1)
  }
  function changeView(value: FileView) {
    setView(value)
    try { localStorage.setItem('patool-file-view', value) } catch { /* Storage may be unavailable. */ }
  }
  function openFromKeyboard(nextFolder: string, nextItem?: string) {
    if (nextFolder === folder) return
    open(nextFolder)
    keyboardFolderFocus.current = { folder: nextFolder, item: nextItem }
    fileArea.current?.focus({ preventScroll: true })
  }
  function visiblePaths(scope: HTMLElement | null = container.current) { return fileRows(scope).map(node => node.dataset.fileItem!) }
  function select(item: Item, event: Pick<MouseEvent, 'ctrlKey' | 'metaKey' | 'shiftKey' | 'currentTarget'>) {
    const visible = visiblePaths(event.currentTarget.closest<HTMLElement>('.file-column-items') ?? container.current)
    setSelected(current => selectFiles(current, item.path, visible, anchor.current, event.ctrlKey || event.metaKey, event.shiftKey))
    if (!event.shiftKey) anchor.current = item.path
  }
  function startMarquee(event: PointerEvent<HTMLDivElement>) {
    const pane = container.current
    if (busy || modal || marquee.current || event.defaultPrevented || event.pointerType !== 'mouse' || event.button !== 0 ||
      !(event.target instanceof Element) || !pane?.contains(event.target) ||
      event.target.closest('[data-file-item], button, input, a, .file-column-heading, .file-column-resize')) return
    const bounds = pane.getBoundingClientRect()
    if (event.clientX >= bounds.left + pane.clientLeft + pane.clientWidth ||
      event.clientY >= bounds.top + pane.clientTop + pane.clientHeight) return
    const point = { x: event.clientX, y: event.clientY }
    marquee.current = { pointer: event.pointerId, start: point, end: point, initial: selected, additive: event.ctrlKey || event.metaKey, moved: false }
    event.preventDefault()
    event.currentTarget.focus({ preventScroll: true })
    event.currentTarget.setPointerCapture(event.pointerId)
  }
  function updateMarquee(event?: PointerEvent<HTMLDivElement>) {
    const drag = marquee.current
    const pane = container.current
    const area = fileArea.current
    if (!drag || !pane || !area) return
    if (event) {
      if (event.pointerId !== drag.pointer) return
      drag.end = { x: event.clientX, y: event.clientY }
    }
    if (!drag.moved && Math.hypot(drag.start.x - drag.end.x, drag.start.y - drag.end.y) < 4) return
    drag.moved = true
    const bounds = pane.getBoundingClientRect()
    const areaBounds = area.getBoundingClientRect()
    const paneLeft = bounds.left + pane.clientLeft
    const paneTop = bounds.top + pane.clientTop
    const clipX = (x: number) => Math.max(paneLeft, Math.min(x, paneLeft + pane.clientWidth))
    const clipY = (y: number) => Math.max(paneTop, Math.min(y, paneTop + pane.clientHeight))
    const left = clipX(Math.min(drag.start.x, drag.end.x))
    const right = clipX(Math.max(drag.start.x, drag.end.x))
    const top = clipY(Math.min(drag.start.y, drag.end.y))
    const bottom = clipY(Math.max(drag.start.y, drag.end.y))
    setSelectionBox({ left: left - areaBounds.left, top: top - areaBounds.top, width: right - left, height: bottom - top })
    const hits = fileRows(pane).filter(row => {
      const rect = row.getBoundingClientRect()
      const column = row.closest('.file-column-items')?.getBoundingClientRect()
      return Math.min(rect.right, right, column?.right ?? right) > Math.max(rect.left, left, column?.left ?? left) &&
        Math.min(rect.bottom, bottom, column?.bottom ?? bottom) > Math.max(rect.top, top, column?.top ?? top)
    }).map(row => row.dataset.fileItem!)
    setSelected(drag.additive ? [...new Set([...drag.initial, ...hits])] : hits)
    return hits
  }
  function endMarquee(cancelled: boolean) {
    const drag = marquee.current
    if (!drag) return
    marquee.current = null
    setSelectionBox(undefined)
    if (cancelled && drag.moved) setSelected(drag.initial)
    if (fileArea.current?.hasPointerCapture(drag.pointer)) fileArea.current.releasePointerCapture(drag.pointer)
  }
  function restoreDialogFocus(event: Event) {
    const trigger = dialogTrigger.current
    dialogTrigger.current = null
    if (!trigger) return
    event.preventDefault()
    const target = trigger.isConnected ? trigger : container.current?.closest<HTMLElement>('.file-context-area')
    target?.focus({ preventScroll: true })
  }
  function showModal(value: 'info' | 'media-info' | 'rename' | 'delete' | 'mkdir' | 'embed-subtitle' | 'compare', trigger?: HTMLElement) {
    if (busy) return
    if (value === 'delete') dialogTrigger.current = trigger ?? dialogTrigger.current ?? fileArea.current
    if (value === 'compare') {
      if (!canCompare) return
      dialogTrigger.current = trigger ?? fileArea.current
      setComparisonFiles([chosen[0], chosen[1]])
      return
    }
    if (value === 'embed-subtitle') {
      if (!canEmbed) return
      if (selected.length > 100) { setActionError('Pilih maksimal 99 file SRT untuk satu video.'); return }
      setActionError('')
      setStatusMessage('')
      setOverwriteVideo(true)
      setName(muxVideos[0].name.replace(/\.(mp4|mkv)$/i, '-sub.$1'))
      setModal(value)
      return
    }
    setActionError(''); setName(value === 'mkdir' ? '' : chosen[0]?.name ?? ''); setModal(value)
  }
  async function mutate(action: 'rename' | 'delete' | 'mkdir' | 'embed-subtitle') {
    if (action === 'embed-subtitle' && !canEmbed) return
    setBusy(true); setActionError('')
    try {
      const paths = action === 'embed-subtitle' ? [muxVideos[0].path, ...muxSubtitles.map(item => item.path)]
        : action === 'mkdir' ? [folder || '.'] : topLevelPaths(selected)
      const details = action === 'embed-subtitle' && overwriteVideo ? { overwrite: true } as const
        : action === 'delete' ? undefined : { name }
      const result = await fileAction(action, paths, details)
      if (action === 'embed-subtitle' && result.completed.length) setStatusMessage(`Subtitle berhasil ditanam di ${result.completed[0]}.`)
      if (action === 'delete' && result.completed.length) setStatusMessage(`${result.completed.length} item dipindahkan ke Trash.`)
      if (result.completed.length) { setRevision(value => value + 1); setModal(null) }
      const message = failureMessage(result)
      if (message) setActionError(message)
      else setModal(null)
    } catch (e) { setActionError(e instanceof Error ? e.message : 'Operasi gagal.') }
    finally { setBusy(false) }
  }
  async function repairPreview(trigger?: HTMLElement) {
    if (!previewSource || busy || modal) return
    dialogTrigger.current = trigger ?? container.current?.closest<HTMLElement>('.file-context-area') ?? null
    setName(previewSource.name)
    setActionError('')
    setStatusMessage('')
    setBusy(true)
    setModal('preview-copy')
    try {
      const result = await fileAction('remux', [previewSource.path])
      setActionError(failureMessage(result))
      setStatusMessage(result.completed.length ? `Salinan preview siap: ${result.completed[0].split('/').pop()}` : '')
      if (result.completed.length) setRevision(value => value + 1)
    } catch (e) {
      setActionError(e instanceof Error ? e.message : 'Salinan preview gagal dibuat.')
    } finally {
      setBusy(false)
      setModal(null)
    }
  }
  function cut() {
    const paths = topLevelPaths(selected)
    if (!paths.length || busy) return
    if (paths.length > 100) { setActionError('Pilih maksimal 100 item untuk dipindahkan sekaligus.'); return }
    setCutPaths(paths); setActionError(''); setStatusMessage('')
  }
  function endDrag() { setDragPaths([]); setDropTarget(undefined) }
  function startDrag(event: DragEvent, item: Item) {
    const paths = topLevelPaths(selected.includes(item.path) ? selected : [item.path])
    if (busy || modal || paths.length > 100) {
      event.preventDefault()
      if (paths.length > 100) setActionError('Pilih maksimal 100 item untuk dipindahkan sekaligus.')
      return
    }
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData(moveType, '1')
    setDragPaths(paths); setActionError(''); setStatusMessage('')
  }
  async function move(paths: string[], destination: string, paste = false) {
    if (busy || modal) return
    const sources = pathsToMove(paths, destination)
    if (!sources.length) return
    setBusy(true); setActionError(''); setStatusMessage('')
    try {
      const result = await fileAction('move', sources, { destination: destination || '.' })
      if (result.completed.length) {
        setStatusMessage(`${result.completed.length} item dipindahkan ke ${folderLabel(destination)}.`)
        setRevision(value => value + 1)
      }
      setCutPaths(current => paste ? sources.filter(path => Object.hasOwn(result.failed, path)) : current.filter(path => !result.completed.some(source => path === source || path.startsWith(source + '/'))))
      setActionError(failureMessage(result))
    } catch (e) { setActionError(e instanceof Error ? e.message : 'Gagal memindahkan item.') }
    finally { setBusy(false) }
  }
  async function wrapVideo(item: Item) {
    if (busy || modal) return
    setBusy(true); setActionError(''); setStatusMessage('')
    try {
      const result = await fileAction('wrap-video', [item.path])
      if (result.completed.length) {
        setStatusMessage(`${item.name} dipindahkan ke ${folderLabel(result.completed[0])}.`)
        setCutPaths(current => current.filter(path => path !== item.path))
        setRevision(value => value + 1)
      }
      setActionError(failureMessage(result))
    } catch (e) { setActionError(e instanceof Error ? e.message : 'Gagal memindahkan video ke folder baru.') }
    finally { setBusy(false) }
  }
  function uploadFiles(files: File[]) {
    if (!files.length || busy) return
    setActionError('')
    enqueueUpload(files, folder)
  }
  function download() {
    const paths = topLevelPaths(selected)
    if (paths.length > 100) { setActionError('Pilih maksimal 100 item untuk download sekaligus.'); return }
    const one = paths.length === 1 ? known.current.get(paths[0]) : undefined
    const url = one && !one.directory ? `/api/files/download?${query(one.path)}` : `/api/files/archive?${new URLSearchParams(paths.map(path => ['path', path]))}`
    const link = document.createElement('a'); link.href = url; link.download = ''; link.click()
  }
  function shortcuts(event: KeyboardEvent<HTMLDivElement>) {
    if (event.defaultPrevented || modal || event.repeat || event.nativeEvent.isComposing) return
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'a') { event.preventDefault(); setSelected(visiblePaths(event.currentTarget)) }
    if (event.key === 'Escape') setSelected([])
    if (selected.length && event.key === 'Delete' && !event.metaKey && !event.ctrlKey && !event.altKey && !event.shiftKey) {
      event.preventDefault()
      showModal('delete', event.target instanceof HTMLElement ? event.target : undefined)
    }
    if (selected.length === 1 && event.key === 'F2') { event.preventDefault(); showModal('rename') }
  }
  function navigateFiles(event: KeyboardEvent<HTMLDivElement>) {
    const { key, target, currentTarget } = event
    if (key === 'Escape' && marquee.current) {
      event.preventDefault()
      endMarquee(true)
      return
    }
    if (event.defaultPrevented || modal || event.altKey || event.ctrlKey || event.metaKey || event.nativeEvent.isComposing ||
      !['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(key) || !(target instanceof HTMLElement) ||
      !currentTarget.contains(target)) return
    const row = target.closest<HTMLElement>('[data-file-item]')
    if (target !== currentTarget && target !== row && !target.matches('input[type="checkbox"], .tree-expander')) return

    const column = row?.closest<HTMLElement>('.file-column') ?? container.current?.querySelector<HTMLElement>('.file-column[data-current]')
    const scope = columns ? column : container.current
    const rows = fileRows(scope)
    const index = row ? rows.indexOf(row) : -1
    const path = row?.dataset.fileItem
    const item = path ? known.current.get(path) : undefined
    function focus(next?: HTMLElement, followColumn = false) {
      const nextItem = next?.dataset.fileItem ? known.current.get(next.dataset.fileItem) : undefined
      if (!next || !nextItem) return
      next.focus({ preventScroll: true })
      next.scrollIntoView({ block: 'nearest', inline: 'nearest' })
      if (followColumn && columns && !event.shiftKey) {
        const nextFolder = nextItem.directory ? nextItem.path : column?.dataset.folder ?? ''
        if (nextFolder !== folder) {
          open(nextFolder, nextItem.path)
          return
        }
      }
      select(nextItem, { currentTarget: next, ctrlKey: false, metaKey: false, shiftKey: event.shiftKey })
    }
    event.preventDefault()
    if (key === 'ArrowUp' || key === 'ArrowDown') {
      const step = view === 'grid' && scope ? getComputedStyle(scope).gridTemplateColumns.split(' ').length : 1
      focus(index < 0 ? rows[0] : rows[index + (key === 'ArrowUp' ? -step : step)], true)
      return
    }
    if (view === 'grid') {
      focus(index < 0 ? rows[0] : rows[index + (key === 'ArrowLeft' ? -1 : 1)])
      return
    }
    if (columns) {
      if (key === 'ArrowLeft' && column) {
        focus(fileRows(column.previousElementSibling).find(parent => parent.dataset.fileItem === column.dataset.folder))
      } else if (key === 'ArrowRight' && item?.directory) {
        const childColumn = column?.nextElementSibling
        if (childColumn instanceof HTMLElement && childColumn.dataset.folder === item.path) {
          const first = fileRows(childColumn)[0]
          if (first) focus(first)
          else {
            if (entries === null) keyboardFolderFocus.current = { folder: item.path }
            fileArea.current?.focus({ preventScroll: true })
          }
        } else openFromKeyboard(item.path)
      } else if (!row) focus(rows[0])
      return
    }
    if (view === 'tree' && !search.trim() && row && item) {
      const expander = row.querySelector<HTMLButtonElement>('.tree-expander')
      const expanded = expander?.getAttribute('aria-expanded') === 'true'
      if (key === 'ArrowRight' && expander) {
        if (!expanded) expander.click()
        else focus(rows[index + 1]?.dataset.fileItem?.startsWith(item.path + '/') ? rows[index + 1] : undefined)
      } else if (key === 'ArrowLeft') {
        if (expanded) expander?.click()
        else {
          const parent = item.path.slice(0, Math.max(0, item.path.lastIndexOf('/')))
          focus(rows.find(row => row.dataset.fileItem === parent))
        }
      }
      return
    }
    if (key === 'ArrowRight' && item?.directory) openFromKeyboard(item.path)
    else if (key === 'ArrowLeft' && folder) openFromKeyboard(folder.slice(0, Math.max(0, folder.lastIndexOf('/'))), folder)
    else if (!row) focus(rows[0])
  }
  function openItem(item: Item, trigger?: HTMLElement) {
    if (item.directory) { open(item.path); return }
    dialogTrigger.current = trigger ?? container.current?.closest<HTMLElement>('.file-context-area') ?? null
    setActionError('')
    setSelected([item.path])
    setModal(previewMode(item))
  }
  function createWorkflow(trigger: HTMLElement | null) {
    dialogTrigger.current = trigger
    setWorkflowSources(chosen.map(item => item.path))
    setModal('workflow')
  }
  function renderItem(item: Item, depth = 0, expand?: ReactNode, folderSize?: number) {
    known.current.set(item.path, item)
    const active = selected.includes(item.path)
    const columnFolder = columns && item.directory
    const columnSize = item.directory ? folderSize : item.size
    const kind = fileKind(item)
    return <ContextMenu.Root key={item.path}>
      <ContextMenu.Trigger asChild>
        <div className={`file-item ${active ? 'is-selected' : ''}`} data-file-item={item.path} role="option" aria-selected={active} tabIndex={0}
          draggable={!busy} onDragStart={event => startDrag(event, item)} onDragEnd={endDrag}
          data-drop-folder={item.directory ? item.path : undefined} data-drop-active={dropTarget === item.path || undefined}
          data-moving={dragPaths.includes(item.path) || cutPaths.includes(item.path) || undefined}
          data-open-folder={columnFolder && (folder === item.path || folder.startsWith(item.path + '/')) || undefined}
          onClick={event => {
            event.currentTarget.focus({ preventScroll: true })
            if (columnFolder && !event.ctrlKey && !event.metaKey && !event.shiftKey) {
              if (item.path !== folder) open(item.path)
            } else select(item, event)
          }} onDoubleClick={event => { if (!columnFolder) openItem(item, event.currentTarget) }}
          onContextMenu={() => { if (!active) { setSelected([item.path]); anchor.current = item.path } }}
          onKeyDown={event => {
            if (event.target !== event.currentTarget) return
            if (event.key === 'Enter') {
              event.preventDefault()
              if (item.directory) openFromKeyboard(item.path)
              else openItem(item, event.currentTarget)
            }
            if (event.key === ' ') { event.preventDefault(); select(item, { ...event, currentTarget: event.currentTarget, ctrlKey: true }) }
          }}>
          <div className="file-primary" style={{ '--tree-depth': depth } as CSSProperties}>
            <input type="checkbox" checked={active} aria-label={`Pilih ${item.name}`} onClick={event => { event.stopPropagation(); event.currentTarget.focus({ preventScroll: true }) }} onDoubleClick={event => event.stopPropagation()} onChange={() => { setSelected(current => selectFiles(current, item.path, [], '', true, false)); anchor.current = item.path }} />
            {expand}
            <HugeiconsIcon icon={fileIcons[kind]} className="file-type-icon" data-kind={kind} size={view === 'grid' ? 36 : columns ? 16 : 20} aria-hidden="true" />
            <span className="file-label" title={item.name}>{item.name}{search.trim() && <small className="file-result-path">{item.path}</small>}</span>
            {item.progress && <span className="file-progress" data-progress={item.progress} role="img"
              title={item.progress === 'complete' ? 'Pipeline lengkap · subtitle tertanam' : 'Sudah diproses sebagian'}
              aria-label={item.progress === 'complete' ? 'Pipeline lengkap' : 'Sudah diproses sebagian'}>
              <HugeiconsIcon icon={CheckmarkCircle02Icon} size={14} aria-hidden="true" />
            </span>}
            {columns && typeof columnSize === 'number' && <span className="file-column-size" title={columnFolder ? 'Total isi folder' : undefined}>{size(columnSize)}</span>}
            {columnFolder && <HugeiconsIcon icon={ArrowRight01Icon} className="file-column-chevron" size={14} />}
          </div>
          <span className="file-meta file-size">{item.directory ? 'Folder' : size(item.size)}</span>
          <time className="file-meta file-date" dateTime={item.modified}>{new Date(item.modified).toLocaleString('id-ID', { dateStyle: 'medium', timeStyle: 'short' })}</time>
        </div>
      </ContextMenu.Trigger>
      <ContextMenu.Portal><ContextMenu.Content className="file-context" collisionPadding={8}>
        <ContextMenu.Label className="file-context-label">{active ? selected.length : 1} item</ContextMenu.Label>
        {chosenPreview === 'image' && <ContextMenu.Item onSelect={() => openItem(chosen[0])}><HugeiconsIcon icon={Image01Icon} size={16} />Preview gambar</ContextMenu.Item>}
        {chosen.length === 1 && !chosen[0].directory && isRestorePhoto(chosen[0].name) && <ContextMenu.Item onSelect={() => { const url = new URL(location.href); url.searchParams.set('photo', chosen[0].path); url.hash = 'keep'; navigate(url) }}><HugeiconsIcon icon={Image01Icon} size={16} />Restorasi wajah</ContextMenu.Item>}
        {chosenPreview === 'text' && <ContextMenu.Item onSelect={() => openItem(chosen[0])}><HugeiconsIcon icon={FileTextIcon} size={16} />Preview teks</ContextMenu.Item>}
        {(canCreateBatch || (chosen.length === 1 && !chosen[0].directory && isSubtitleMedia(chosen[0].name))) && <ContextMenu.Sub>
          <ContextMenu.SubTrigger><HugeiconsIcon icon={Layers01Icon} size={16} />Actions<HugeiconsIcon className="file-context-chevron" icon={ArrowRight01Icon} size={14} /></ContextMenu.SubTrigger>
          <ContextMenu.Portal><ContextMenu.SubContent className="file-context" sideOffset={4} collisionPadding={8}>
            {(canProcessVideo || canCreateBatch) &&
              <ContextMenu.Item disabled={busy} onSelect={() => createWorkflow(
                fileRows(fileArea.current ?? undefined).find(row => row.dataset.fileItem === item.path) ?? fileArea.current
              )}><HugeiconsIcon icon={GitBranchIcon} size={16} />Buat pipeline</ContextMenu.Item>}
            {canProcessVideo && <ContextMenu.Separator />}
            {previewSource && <>
              <ContextMenu.Item disabled={busy} aria-keyshortcuts="Meta+C" onSelect={() => void repairPreview()}><HugeiconsIcon icon={Video01Icon} size={16} />Buat salinan preview<kbd aria-hidden="true">⌘C</kbd></ContextMenu.Item>
              <ContextMenu.Separator />
            </>}
            {!canCreateBatch && <ContextMenu.Item onSelect={() => { const url = new URL(location.href); url.searchParams.set('media', chosen[0].path); url.hash = 'subtitle'; navigate(url) }}><HugeiconsIcon icon={SubtitleIcon} size={16} />Run Job Subtitle</ContextMenu.Item>}
            {canProcessVideo && <>
              <ContextMenu.Item onSelect={() => { const url = new URL(location.href); url.searchParams.set('video', chosen[0].path); url.hash = 'kiyo'; navigate(url) }}><HugeiconsIcon icon={Video01Icon} size={16} />Run Job Kiyo / LTX</ContextMenu.Item>
              <ContextMenu.Item onSelect={() => { const url = new URL(location.href); url.searchParams.set('video', chosen[0].path); url.hash = 'compress'; navigate(url) }}><HugeiconsIcon icon={Layers01Icon} size={16} />Run Job Compress</ContextMenu.Item>
            </>}
            {!canCreateBatch && videoType(chosen[0].name) && <>
              <ContextMenu.Separator />
              <ContextMenu.Item onSelect={() => setModal('video')}><HugeiconsIcon icon={PlayIcon} size={16} />Play video</ContextMenu.Item>
            </>}
          </ContextMenu.SubContent></ContextMenu.Portal>
        </ContextMenu.Sub>}
        {chosen.length === 1 && /\.(srt|vtt)$/i.test(chosen[0].name) && <ContextMenu.Item onSelect={() => setModal('subtitle')}><HugeiconsIcon icon={SubtitleIcon} size={16} />Buka subtitle</ContextMenu.Item>}
        {infoMode === 'media-info' && <ContextMenu.Item onSelect={() => showModal('media-info')}><HugeiconsIcon icon={InformationCircleIcon} size={16} />Video info</ContextMenu.Item>}
        {chosen.length === 1 && !chosen[0].directory && (isSubtitleMedia(chosen[0].name) || /\.(srt|vtt)$/i.test(chosen[0].name)) && <ContextMenu.Separator />}
        <ContextMenu.Item onSelect={() => showModal('info')}><HugeiconsIcon icon={InformationCircleIcon} size={16} />Info file</ContextMenu.Item>
        <ContextMenu.Item disabled={selected.length !== 1} onSelect={() => showModal('rename')}><HugeiconsIcon icon={Edit02Icon} size={16} />{chosen.length === 1 && chosen[0].directory ? 'Rename folder' : 'Rename'}</ContextMenu.Item>
        {chosen.length === 1 && !chosen[0].directory && /\.(mp4|mkv)$/i.test(chosen[0].name) && <>
          <ContextMenu.Separator />
          <ContextMenu.Item disabled={busy} onSelect={() => void wrapVideo(chosen[0])}><HugeiconsIcon icon={FolderAddIcon} size={16} />Jadikan folder</ContextMenu.Item>
          <ContextMenu.Separator />
        </>}
        <ContextMenu.Item disabled={busy} onSelect={cut}><HugeiconsIcon icon={ScissorsIcon} size={16} />Potong</ContextMenu.Item>
        {active && canCompare && <ContextMenu.Item disabled={busy} onSelect={() => showModal('compare')}><HugeiconsIcon icon={Layers01Icon} size={16} />Bandingkan video</ContextMenu.Item>}
        {active && canEmbed && <ContextMenu.Item disabled={busy} onSelect={() => showModal('embed-subtitle')}><HugeiconsIcon icon={SubtitleIcon} size={16} />Tanam subtitle</ContextMenu.Item>}
        <ContextMenu.Item onSelect={download}><HugeiconsIcon icon={Download04Icon} size={16} />Download{selected.length > 1 ? ' ZIP' : ''}</ContextMenu.Item>
        <ContextMenu.Separator />
        <ContextMenu.Item className="destructive" onSelect={() => showModal('delete')}><HugeiconsIcon icon={Delete02Icon} size={16} />Delete</ContextMenu.Item>
      </ContextMenu.Content></ContextMenu.Portal>
    </ContextMenu.Root>
  }
  const parts = folder.split('/').filter(Boolean)
  const filtered = entries?.filter(item => matchesFile(item, search, filter)) ?? []
  const canPaste = !busy && pathsToMove(cutPaths, folder).length > 0
  function breadcrumb(path: string, label: string) {
    return <button type="button" aria-current={path === folder ? 'location' : undefined} data-drop-folder={path} data-drop-active={dropTarget === path || undefined} onClick={() => open(path)}>{label}</button>
  }
  function resetSelection() { setSelected([]); anchor.current = '' }
  function resetFilters() { setSearch(''); setFilter('all'); resetSelection() }
  function emptyState(noMatches: boolean) {
    return <div className="files-empty files-empty-state">
      <div className="files-empty-icon"><HugeiconsIcon icon={noMatches ? Search01Icon : FolderOpenIcon} size={22} aria-hidden="true" /></div>
      <div role="status">
        <p className="files-empty-title">{noMatches ? 'Tidak ada hasil' : 'Folder kosong'}</p>
        <p>{noMatches ? 'Coba kata kunci lain atau reset filter.' : 'Seret file ke sini untuk menguploadnya.'}</p>
      </div>
      {noMatches
        ? <Button variant="outline" size="sm" onClick={resetFilters}>Reset pencarian & filter</Button>
        : <Button variant="outline" size="sm" disabled={busy} onClick={() => uploadInput.current?.click()}>Pilih file</Button>}
    </div>
  }
  function hasFiles(event: DragEvent) { return event.dataTransfer.types.includes('Files') }
  return <section className="file-explorer" aria-label="File explorer Downloads"
    onKeyDown={event => {
      if (event.defaultPrevented || modal || (event.target instanceof Element && event.target.closest('input:not([type="checkbox"]), select, textarea, [contenteditable], [role="menu"], [role="alertdialog"]'))) return
      if (event.key === 'Escape' && cutPaths.length && !busy) setCutPaths([])
      if (!busy && selected.length) {
        const action = fileShortcut(event.nativeEvent)
        if (action === 'preview' && previewSource && window.getSelection()?.isCollapsed !== false) {
          event.preventDefault()
          void repairPreview(event.target instanceof HTMLElement ? event.target : undefined)
          return
        }
        if (action === 'download') { event.preventDefault(); download(); return }
        if (action === 'info' || action === 'delete' || (action === 'rename' && selected.length === 1)) {
          event.preventDefault()
          if (event.target instanceof HTMLElement) dialogTrigger.current = event.target
          showModal(action === 'info' ? infoMode : action)
          return
        }
      }
      if (!(event.ctrlKey || event.metaKey)) return
      if (event.key.toLowerCase() === 'x' && selected.length) { event.preventDefault(); cut() }
      if (event.key.toLowerCase() === 'v' && canPaste) { event.preventDefault(); void move(cutPaths, folder, true) }
    }}
    onDragEnter={event => { if (hasFiles(event)) { event.preventDefault(); dragDepth.current++; if (!modal && !busy) setDragging(true) } }}
    onDragOver={event => {
      if (dragPaths.length && event.dataTransfer.types.includes(moveType)) {
        const path = dropFolder(event.target)
        const valid = path !== undefined && !busy && !modal && pathsToMove(dragPaths, path).length > 0
        if (valid) event.preventDefault()
        event.dataTransfer.dropEffect = valid ? 'move' : 'none'
        setDropTarget(valid ? path : undefined)
      } else if (hasFiles(event)) {
        event.preventDefault()
        event.dataTransfer.dropEffect = modal || busy ? 'none' : 'copy'
      }
    }}
    onDragLeave={event => {
      if (hasFiles(event)) {
        dragDepth.current = Math.max(0, dragDepth.current - 1)
        if (!dragDepth.current) setDragging(false)
      }
      if (dropFolder(event.target) === dropTarget && dropFolder(event.relatedTarget) !== dropTarget) setDropTarget(undefined)
    }}
    onDrop={event => {
      if (dragPaths.length && event.dataTransfer.types.includes(moveType)) {
        event.preventDefault()
        const path = dropFolder(event.target)
        endDrag()
        if (path !== undefined) void move(dragPaths, path)
        return
      }
      if (!hasFiles(event)) return
      event.preventDefault(); dragDepth.current = 0; setDragging(false)
      if (modal || busy) return
      const items = Array.from(event.dataTransfer.items)
      if (items.some(item => item.webkitGetAsEntry?.()?.isDirectory)) { setActionError('Drop folder belum didukung. Pilih file untuk diupload.'); return }
      uploadFiles(Array.from(event.dataTransfer.files))
    }}>
    {dragging && <div className="file-drop-overlay" role="status"><HugeiconsIcon icon={FolderOpenIcon} size={32} /><strong>Lepas file untuk upload</strong><span>Downloads/{folder}</span></div>}
    <div className="files-toolbar">
      <nav className="file-breadcrumb" aria-label="Lokasi folder">{breadcrumb('', 'Downloads')}{parts.map((part, index) => <span key={index}><span aria-hidden="true">/</span>{breadcrumb(parts.slice(0, index + 1).join('/'), part)}</span>)}</nav>
      <div className="header-actions">
        <Button variant="outline" disabled={busy} onClick={event => { dialogTrigger.current = event.currentTarget; setModal('trash') }}><HugeiconsIcon icon={Delete02Icon} size={16} />Trash <strong className="font-bold tabular-nums">{fileTotalSize(totals?.trashBytes)}</strong></Button>
        <Button variant="outline" disabled={busy} onClick={() => showModal('mkdir')}>New Folder</Button>
        <Button variant="outline" disabled={busy} onClick={() => uploadInput.current?.click()}>Upload</Button>
        <input ref={uploadInput} type="file" multiple hidden aria-label="Upload file" onChange={event => { const files = Array.from(event.target.files ?? []); event.target.value = ''; uploadFiles(files) }} />
        <div className="file-view-switch" role="group" aria-label="Mode tampilan">{([{ id: 'tree', label: 'Tree', icon: FolderLibraryIcon }, { id: 'grid', label: 'Grid', icon: GridViewIcon }, { id: 'list', label: 'List', icon: ListViewIcon }, { id: 'columns', label: 'Columns', icon: Layout3ColumnIcon }] as const).map(mode => <Button key={mode.id} variant={view === mode.id ? 'secondary' : 'ghost'} aria-pressed={view === mode.id} aria-label={mode.label} title={mode.label} onClick={() => changeView(mode.id)}><HugeiconsIcon icon={mode.icon} size={16} /><span>{mode.label}</span></Button>)}</div>
        <Button variant="ghost" size="icon" aria-label="Refresh file" title="Refresh file" onClick={() => setRevision(value => value + 1)}><HugeiconsIcon icon={RefreshIcon} size={18} /></Button>
      </div>
    </div>
    <div className="file-filters">
      <div className="file-search"><HugeiconsIcon icon={Search01Icon} size={18} /><Input type="search" aria-label="Cari file" placeholder="Cari nama termasuk subfolder…" value={search} onChange={event => { setSearch(event.target.value); resetSelection() }} /></div>
      <select aria-label="Filter jenis file" value={filter} onChange={event => { setFilter(event.target.value as FileFilter); resetSelection() }}>{([['all', 'Semua jenis'], ['video', 'Video'], ['audio', 'Audio'], ['subtitle', 'Subtitle'], ['image', 'Gambar'], ['folder', 'Folder'], ['other', 'Lainnya']] as const).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select>
      {(search || filter !== 'all') && <Button variant="ghost" size="sm" onClick={resetFilters}>Reset</Button>}
      <span className="ml-auto shrink-0 whitespace-nowrap text-sm text-muted-foreground" title="Total ukuran file yang terlihat di seluruh Downloads">Total Downloads <strong className="font-bold text-foreground tabular-nums">{fileTotalSize(totals?.downloadsBytes)}</strong></span>
      <FileCleanup total={fileTotalSize(totals?.cleanupBytes)} disabled={busy} onResult={result => {
        setStatusMessage(`${result.completed.length} video dipindahkan ke Trash.`)
        setActionError(Object.keys(result.failed).length ? failureMessage(result) : '')
        if (result.completed.length) setRevision(value => value + 1)
      }} />
    </div>
    <div className="file-selection-bar">
      <span role="status">{dragPaths.length ? dropTarget === undefined ? `Seret ${dragPaths.length} item ke folder tujuan` : `Lepas untuk pindah ke ${folderLabel(dropTarget)}` : busy && !modal ? 'Memindahkan item…' : cutPaths.length ? `${cutPaths.length} item dipotong. Buka folder tujuan lalu tempel.` : selected.length ? `${selected.length} dipilih` : `${filtered.length} dari ${entries?.length ?? 0} item`}</span>
      {cutPaths.length > 0 && <><Button variant="outline" size="sm" disabled={!canPaste} onClick={() => void move(cutPaths, folder, true)}><HugeiconsIcon icon={ClipboardPasteIcon} size={16} />Tempel di sini</Button><Button variant="ghost" size="sm" disabled={busy} onClick={() => setCutPaths([])}>Batal potong</Button></>}
      {selected.length > 0 && <>
        {selected.length === 1 && (chosen[0]?.directory || chosenPreview) &&
          <Button className="file-open-touch" variant="outline" size="sm" onClick={event => openItem(chosen[0], event.currentTarget)}>{chosen[0].directory ? 'Buka folder' : 'Preview'}</Button>}
        {!detailsItem && <Button variant="ghost" size="sm" aria-keyshortcuts="I" onClick={() => showModal(infoMode)}>{infoMode === 'media-info' ? 'Video info' : 'Info'} <kbd aria-hidden="true">I</kbd></Button>}
        <Button variant="ghost" size="sm" aria-keyshortcuts="R" disabled={selected.length !== 1} onClick={() => showModal('rename')}>Rename <kbd aria-hidden="true">R</kbd></Button>
        <Button variant="ghost" size="sm" disabled={busy} onClick={cut}>Potong</Button>
        {canCreateBatch && <Button variant="ghost" size="sm" disabled={busy} onClick={event => createWorkflow(event.currentTarget)}><HugeiconsIcon icon={GitBranchIcon} size={16} />Buat pipeline</Button>}
        {canCompare && <Button variant="ghost" size="sm" disabled={busy} onClick={event => showModal('compare', event.currentTarget)}><HugeiconsIcon icon={Layers01Icon} size={16} />Bandingkan video</Button>}
        <Button variant="ghost" size="sm" aria-keyshortcuts="D" onClick={download}>Download <kbd aria-hidden="true">D</kbd></Button>
        <Button variant="ghost" size="sm" aria-keyshortcuts="Meta+Backspace Meta+Delete" className="destructive" onClick={event => showModal('delete', event.currentTarget)}>Delete <kbd aria-hidden="true">⌘⌫</kbd></Button>
        {previewSource && <Button variant="ghost" size="sm" aria-keyshortcuts="Meta+C" disabled={busy} onClick={event => void repairPreview(event.currentTarget)}>Buat salinan preview <kbd aria-hidden="true">⌘C</kbd></Button>}
        <Button variant="ghost" size="sm" onClick={resetSelection}>Batal pilih</Button>
      </>}
    </div>
    {statusMessage && <p className="upload-complete" role="status">{statusMessage}</p>}
    {(error || (!modal && actionError)) && <div className="error" role="alert"><span>{error || actionError}</span><Button variant="ghost" onClick={() => setRevision(value => value + 1)}>Refresh</Button></div>}
    <ContextMenu.Root>
      <ContextMenu.Trigger asChild><div ref={fileArea} className="file-context-area" tabIndex={0} aria-label="Area file" onKeyDown={navigateFiles}
        onPointerDown={startMarquee} onPointerMove={updateMarquee} onScrollCapture={() => { if (marquee.current?.moved) updateMarquee() }}
        onPointerUp={event => {
          if (marquee.current?.pointer !== event.pointerId) return
          const hits = updateMarquee(event)
          if (hits) anchor.current = hits.at(-1) ?? ''
          endMarquee(false)
        }}
        onLostPointerCapture={event => { if (marquee.current?.pointer === event.pointerId) endMarquee(true) }}>
    {columns ? <div className="file-columns-layout">
      <div ref={container} className="file-items view-columns">
        {['Downloads', ...parts].map((label, index) => {
          const path = parts.slice(0, index).join('/')
          const current = path === folder
          const currentEntries = listed.current.folder === folder && !listed.current.search.trim() ? entries : null
          return <FileColumn key={path} path={path} entries={current ? currentEntries : undefined} revision={listingRevision}>{(items, columnError, folderSizes) => {
            const visible = items?.filter(item => matchesFile(item, '', filter))
            return <>
              <div className="file-column-heading" title={folderLabel(path)} data-drop-folder={path} data-drop-active={dropTarget === path || undefined}>{label}</div>
              <div className="file-column-items" role={visible ? 'listbox' : undefined} aria-label={visible ? folderLabel(path) : undefined} aria-multiselectable={visible ? true : undefined} onKeyDown={shortcuts}>
                {columnError ? <p className="file-column-message" role="alert">{columnError}</p> : !visible ? <FileLoading label="Memuat folder…" count={5} compact /> : visible.map(item => renderItem(item, 0, undefined, folderSizes[item.name]))}
              </div>
              {visible && !visible.length && (current ? !error && emptyState(!!items?.length) : !columnError && <p className="file-column-message">{items?.length ? 'Tidak ada item yang cocok.' : 'Folder kosong.'}</p>)}
            </>
          }}</FileColumn>
        })}
      </div>
      <aside className="file-details" aria-label="Info file">
        {detailsItem ? <FileDetails key={`${detailsItem.path}:${detailsItem.modified}`} item={detailsItem} />
          : <p className="file-details-empty">Pilih satu item untuk melihat detail.</p>}
      </aside>
    </div> : error ? null : entries === null ? <FileLoading label={search.trim() ? 'Mencari di subfolder…' : 'Memuat file…'} grid={view === 'grid'} /> : !filtered.length ? emptyState(!!search.trim() || entries.length > 0) : <>
      {view !== 'grid' && <div className="file-list-heading"><span>Nama</span><span>Ukuran</span><span>Diubah</span></div>}
      <div ref={container} className={`file-items view-${view === 'columns' ? 'list' : view}`} role="listbox" aria-label="Daftar file" aria-multiselectable="true" onKeyDown={shortcuts}>
        {filtered.map(item => view === 'tree' && !search.trim() ? <TreeNode key={item.path} item={item} depth={0} render={renderItem} search={search} filter={filter} revision={listingRevision} /> : renderItem(item))}
      </div>
    </>}
      {selectionBox && <div className="file-selection-box" style={selectionBox} aria-hidden="true" />}
      </div></ContextMenu.Trigger>
      <ContextMenu.Portal><ContextMenu.Content className="file-context" collisionPadding={8}>
        <ContextMenu.Label className="file-context-label">{folderLabel(folder)}</ContextMenu.Label>
        <ContextMenu.Item disabled={busy} onSelect={() => showModal('mkdir')}><HugeiconsIcon icon={FolderOpenIcon} size={16} />New Folder</ContextMenu.Item>
        <ContextMenu.Item disabled={busy} onSelect={() => uploadInput.current?.click()}><HugeiconsIcon icon={Upload04Icon} size={16} />Upload</ContextMenu.Item>
        <ContextMenu.Item disabled={!canPaste} onSelect={() => void move(cutPaths, folder, true)}><HugeiconsIcon icon={ClipboardPasteIcon} size={16} />Tempel di sini</ContextMenu.Item>
        <ContextMenu.Separator />
        <ContextMenu.Item onSelect={() => setRevision(value => value + 1)}><HugeiconsIcon icon={RefreshIcon} size={16} />Refresh</ContextMenu.Item>
      </ContextMenu.Content></ContextMenu.Portal>
    </ContextMenu.Root>
    {comparisonFiles && <Suspense fallback={<ComparisonLoading />}>
      <VideoComparison input={comparisonFiles[0].path} output={comparisonFiles[1].path} fileNames={[comparisonFiles[0].name, comparisonFiles[1].name]}
        onClose={() => setComparisonFiles(null)} onCloseAutoFocus={restoreDialogFocus} />
    </Suspense>}
    <Dialog.Root open={fileModal !== null} onOpenChange={open => { if (!open && !busy) setModal(null) }}>
      <Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className={`file-dialog ${isFilePreview || modal === 'trash' ? `${modal}-dialog` : ''}`} onEscapeKeyDown={event => { if (busy) event.preventDefault() }} onPointerDownOutside={event => { if (busy) event.preventDefault() }}
        onOpenAutoFocus={event => {
          if (modal !== 'delete' || !confirmTrash.current) return
          event.preventDefault()
          confirmTrash.current.focus()
        }}
        onCloseAutoFocus={restoreDialogFocus}>
        {modal === 'workflow' ? <FileWorkflowForm sources={workflowSources} busy={busy} setBusy={setBusy} /> : modal === 'trash' ? <>
          <Dialog.Title>Trash</Dialog.Title>
          <Dialog.Description>Item dihapus permanen 3 hari setelah dipindahkan ke Trash.</Dialog.Description>
          <FileTrash busy={busy} setBusy={setBusy} onChange={() => setRevision(value => value + 1)} />
        </> : modal === 'preview-copy' ? <>
          <Dialog.Title>Membuat salinan preview</Dialog.Title>
          <Dialog.Description className="break-all">{name}</Dialog.Description>
          <div role="status" className="flex items-center gap-2 text-sm text-muted-foreground">
            <HugeiconsIcon icon={Loading03Icon} className="motion-safe:animate-spin" size={18} aria-hidden="true" />
            Sedang diproses…
          </div>
        </> : <>
          <Dialog.Title>{modal === 'embed-subtitle' ? 'Tanam subtitle' : modal === 'media-info' ? 'Video info' : isFilePreview ? chosen[0]?.name ?? 'Preview file' : modal === 'info' ? 'Info file' : modal === 'mkdir' ? 'New Folder' : modal === 'rename' ? chosen[0]?.directory ? 'Rename folder' : 'Rename' : 'Pindahkan ke Trash'}</Dialog.Title>
          <Dialog.Description className={modal === 'media-info' ? 'media-info-path' : isFilePreview ? 'sr-only' : undefined}>{modal === 'media-info' || isFilePreview ? `Downloads/${chosen[0]?.path ?? ''}` : modal === 'delete' ? `${topLevelPaths(selected).length} item beserta isinya bisa dipulihkan dari Trash dalam 3 hari.` : modal === 'mkdir' ? 'Buat folder di lokasi yang sedang dibuka.' : modal === 'rename' ? chosen[0]?.directory ? 'Masukkan nama folder baru.' : 'Masukkan nama baru, termasuk ekstensi file.' : `${chosen.length} item dipilih.`}</Dialog.Description>
          {modal === 'media-info' && chosen[0] && <MediaMetadata key={chosen[0].path} path={chosen[0].path} />}
          {modal === 'video' && chosen[0] && <Suspense fallback={<VideoLoading />}><VideoPreview key={chosen[0].path} path={chosen[0].path} /></Suspense>}
          {modal === 'image' && chosen[0] && <ImagePreview key={chosen[0].path} item={chosen[0]} />}
          {modal === 'subtitle' && chosen[0] && <SubtitleViewer key={chosen[0].path} path={chosen[0].path} size={chosen[0].size} />}
          {modal === 'text' && chosen[0] && <TextPreview key={chosen[0].path} path={chosen[0].path} />}
          {modal === 'info' && <div className="file-info-list">{chosen.map(item => <dl key={item.path}><dt>Nama</dt><dd>{item.name}</dd><dt>Path</dt><dd>Downloads/{item.path}</dd><dt>Jenis</dt><dd>{item.directory ? 'Folder' : 'File'}</dd><dt>Ukuran</dt><dd>{item.directory ? '—' : size(item.size)}</dd><dt>Diubah</dt><dd>{new Date(item.modified).toLocaleString('id-ID')}</dd></dl>)}</div>}
          {(modal === 'rename' || modal === 'mkdir') && <form id="rename-file" onSubmit={event => { event.preventDefault(); void mutate(modal) }}><label htmlFor="new-file-name">Nama</label><Input autoFocus id="new-file-name" value={name} disabled={busy} onChange={event => setName(event.target.value)} required /></form>}
          {modal === 'embed-subtitle' && canEmbed && <>
            <dl className="media-metadata">
              <div><dt>Video</dt><dd>{muxVideos[0].name}</dd></div>
              <div><dt>Subtitle ({muxSubtitles.length})</dt><dd><ul className="max-h-40 space-y-1 overflow-y-auto">{muxSubtitles.map(item => <li key={item.path} title={item.path}>{item.name}</li>)}</ul></dd></div>
            </dl>
            <form id="embed-subtitle" onSubmit={event => { event.preventDefault(); void mutate('embed-subtitle') }}>
              <label htmlFor="subtitle-output">Nama file hasil</label>
              <Input autoFocus id="subtitle-output" value={overwriteVideo ? muxVideos[0].name : name} disabled={busy || overwriteVideo} onChange={event => setName(event.target.value)} required />
            </form>
            {busy && <p role="status">Sedang menanam subtitle…</p>}
          </>}
          {modal === 'delete' && <ul className="delete-file-list">{topLevelPaths(selected).map(path => <li key={path}>{path}</li>)}</ul>}
          {actionError && <p className="destructive" role="alert">{actionError}</p>}
          {(!isFilePreview || modal === 'subtitle') && <div className="file-dialog-actions" onKeyDown={event => {
            if (modal !== 'delete' || busy || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
            if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
            event.preventDefault()
            const target = event.key === 'ArrowLeft' ? cancelTrash.current : confirmTrash.current
            target?.focus()
          }}>
            {modal === 'embed-subtitle' && <label className="mr-auto flex items-center gap-2 text-sm"><input type="checkbox" checked={overwriteVideo} disabled={busy} onChange={event => { setOverwriteVideo(event.target.checked); setActionError('') }} />Timpa video asli</label>}
            <Button ref={modal === 'delete' ? cancelTrash : undefined} type="button" variant="outline" disabled={busy} onClick={() => setModal(null)}>{modal === 'media-info' || modal === 'info' || modal === 'subtitle' ? 'Tutup' : 'Batal'}</Button>
            {(modal === 'rename' || modal === 'mkdir') && <Button type="submit" form="rename-file" disabled={busy || !name.trim()}>{busy ? 'Menyimpan…' : modal === 'mkdir' ? 'Buat folder' : 'Simpan'}</Button>}
            {modal === 'embed-subtitle' && <Button type="submit" form="embed-subtitle" variant={overwriteVideo ? 'destructive' : 'default'} disabled={busy || (!overwriteVideo && !name.trim())}>{overwriteVideo ? 'Tanam & timpa' : 'Tanam subtitle'}</Button>}
            {modal === 'delete' && <Button ref={confirmTrash} type="button" variant="destructive" disabled={busy} onClick={() => void mutate('delete')}>{busy ? 'Memindahkan…' : 'Pindahkan ke Trash'}</Button>}
          </div>}
          <Dialog.Close asChild><button type="button" className="file-dialog-close" aria-label="Tutup dialog" disabled={busy}><HugeiconsIcon icon={Cancel01Icon} size={18} /></button></Dialog.Close>
        </>}
      </Dialog.Content></Dialog.Portal>
    </Dialog.Root>
  </section>
}
