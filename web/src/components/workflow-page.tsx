import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'
import type { MouseEvent, ReactNode } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { Add01Icon, Cancel01Icon, CheckmarkCircle02Icon, Copy01Icon, Delete02Icon, Edit02Icon, FloppyDiskIcon, GitBranchIcon, FolderOpenIcon, HistoryIcon, Layers01Icon, MoreVerticalIcon, PlayIcon, Search01Icon, SubtitleIcon, Video01Icon, Download04Icon } from '@hugeicons/core-free-icons'
import { ContextMenu, Dialog, Tabs, Toast, Tooltip } from 'radix-ui'
import { Background, Controls, Handle, Position, ReactFlow, ReactFlowProvider, useEdgesState, useNodesState, useReactFlow } from '@xyflow/react'
import type { Connection, Edge, Node, NodeProps } from '@xyflow/react'
import '@xyflow/react/dist/style.css'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Badge } from '@/components/ui/badge'
import { WorkflowDetailSkeleton, WorkflowListSkeleton } from '@/components/workflow-loading'
import { ConfirmDialog } from '@/components/confirm-action'
import { HideCompletedCheckbox, useHideCompleted } from '@/components/job-queue-heading'
import { ElapsedDuration } from '@/components/job-timing'
import { MediaMetadata } from '@/components/media-metadata'
import { bitrateComparison, bitrateComparisonLabel, mediaBitrate, mediaDuration, subtitleLanguage } from '@/lib/media-metadata'
import { MediaPicker } from '@/components/media-picker'
import { isCompressVideo } from '@/lib/compression'
import { jobFileURL } from '@/lib/job-actions'
import { navigate } from '@/lib/navigation'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { WorkflowNodeOutput, WorkflowNodeSettings, WorkflowNodeStatus, WorkflowNodeTiming } from '@/components/workflow-node-settings'
import { WorkflowPresetSelect } from '@/components/workflow-preset-select'
import { defaultWorkflowPreset, defaultWorkflowSettings, newWorkflowURL, workflowKinds, workflowLabels, workflowPresetDefinition, workflowProcessingTime, workflowRequest, workflowRunNodes, workflowStatus, workflowStepActive } from '@/lib/workflow'
import type { WorkflowDefinition, WorkflowKind, WorkflowNode, WorkflowRecord, WorkflowRun, WorkflowStep } from '@/lib/workflow'

const workflowIcons = { input: FolderOpenIcon, kiyo: Video01Icon, compress: Layers01Icon, subtitle: SubtitleIcon, mux: SubtitleIcon, sink: Download04Icon }
const dayTime = new Intl.DateTimeFormat('id-ID', { dateStyle: 'medium', timeStyle: 'short' })
type CanvasNode = Node<{
  kind: WorkflowKind; settings: WorkflowNode['settings']; step?: WorkflowStep; queued?: boolean
  sourceBitrate?: number; onSourceBitrate?: (path: string, bitrate?: number) => void
}, 'workflow'>
const compact = '(max-width: 800px)'
function onCompactChange(update: () => void) {
  const query = matchMedia(compact)
  query.addEventListener('change', update)
  return () => query.removeEventListener('change', update)
}
function makeNodes(definition: WorkflowDefinition): CanvasNode[] {
  return (definition.nodes ?? []).map(({ id, kind, position, settings }) => ({
    id, position, type: 'workflow', dragHandle: '.workflow-node-card', data: { kind, settings },
  }))
}
function makeEdges(definition: WorkflowDefinition): Edge[] {
  return (definition.edges ?? []).map(({ source, target, port }) => ({
    id: `${source}:${target}:${port}`, source, target, sourceHandle: port, targetHandle: port,
    className: port === 'subtitle' ? 'workflow-srt-edge' : undefined,
  }))
}
function serializeDefinition(definition: WorkflowDefinition) {
  return JSON.stringify({
    name: definition.name,
    nodes: (definition.nodes ?? []).map(({ id, position, kind, settings }) => ({ id, position, kind, settings })),
    edges: definition.edges ?? [],
  })
}

function GraphNode({ data, selected }: NodeProps<CanvasNode>) {
  const { kind, settings, step, queued } = data
  const compression = settings.compression
  const targetComparison = compression?.mode === 'bitrate' && !compression.targetSizeMB
    ? bitrateComparison(compression.videoBitrate * 1000, data.sourceBitrate) : undefined
  const subtitleMode = settings.mode === 'id' ? 'JP → EN + ID' : settings.mode === 'en' ? 'English' : 'Bahasa asli'
  const media = kind === 'input' ? settings.path : (kind === 'kiyo' || kind === 'compress') ? step?.video : undefined
  const caption = kind === 'input' ? settings.path?.split('/').at(-1) :
    kind === 'kiyo' ? settings.model === 'kiyo-v4' ? 'Kiyo v4' : 'Kiyo LTX v1' :
      kind === 'compress' ? compression?.codec.toUpperCase() : kind === 'subtitle' ? subtitleMode :
        kind === 'mux' ? 'Soft subtitle' : 'Hasil tahap sebelumnya'
  const facts = kind === 'kiyo' ? [['Sensitivitas', { low: 'Rendah', normal: 'Normal', high: 'Tinggi' }[settings.sensitivity ?? ''] ?? '—'],
    ['Resolusi', settings.max1080 ? 'Maks. 1080p' : 'Resolusi asli'],
    ...((settings.skipCheck ?? true) ? [['Cek awal', 'Dilewati']] : [])] :
    kind === 'compress' && compression ? [['Container', (compression.container ?? 'mp4').toUpperCase()],
      ['Resolusi', compression.resolution === 'original' ? 'Asli' : compression.resolution + 'p'],
      [compression.targetSizeMB ? 'Target ukuran' : compression.mode === 'bitrate' ? 'Bitrate target' : compression.engine === 'cpu' ? 'CRF' : 'CQ',
        compression.targetSizeMB ? compression.targetSizeMB + ' MB' :
          compression.mode === 'bitrate' ? mediaBitrate(compression.videoBitrate * 1000) : String(compression.quality)]] :
      kind === 'subtitle' ? [['Bahasa sumber', settings.language === 'auto' ? 'Otomatis' : subtitleLanguage(settings.language ?? '')], ['Format', 'SRT']] : []
  if ((kind === 'kiyo' || kind === 'compress') && settings.sampleStart !== undefined) {
    facts.push(['Sample', `Mulai ${settings.sampleStart} dtk`])
  }
  return <div className="workflow-node" data-kind={kind} data-selected={selected || undefined}>
    <button type="button" className="workflow-node-card" aria-label={`Atur ${workflowLabels[kind]}`}>
      <span className="app-icon"><HugeiconsIcon icon={workflowIcons[kind]} size={16} aria-hidden="true" /></span>
      <span className="workflow-node-heading"><small>{workflowLabels[kind]}</small><strong title={caption}>{caption || 'Pilih video'}</strong></span>
      {workflowStepActive(step) && <span className="workflow-node-spinner" aria-hidden="true" />}
    </button>
    {facts.length > 0 && <dl className="workflow-node-facts">{facts.map(([label, value]) =>
      <div key={label}><dt>{label}</dt><dd data-bitrate-tone={label === 'Bitrate target' ? targetComparison : undefined}
        title={label === 'Bitrate target' ? bitrateComparisonLabel(targetComparison, data.sourceBitrate) : undefined}>{value}</dd></div>)}</dl>}
    {media && <MediaMetadata key={media} path={media} compact
      sourceBitrate={data.sourceBitrate} onSourceBitrate={data.onSourceBitrate} />}
    <WorkflowNodeStatus step={step} queued={queued} />
    {kind !== 'input' && <WorkflowNodeTiming step={step} compact />}
    {kind !== 'input' && <Handle type="target" id="video" position={Position.Left} className={kind === 'sink' || kind === 'mux' ? 'workflow-video-port' : undefined} aria-label="Masukan video" />}
    {kind !== 'sink' && <Handle type="source" id="video" position={Position.Right} className={kind === 'subtitle' ? 'workflow-video-port' : undefined} aria-label="Keluaran video" />}
    {kind === 'subtitle' && <Handle type="source" id="subtitle" position={Position.Right} className="workflow-srt-port" aria-label="Keluaran SRT" />}
    {(kind === 'sink' || kind === 'mux') && <Handle type="target" id="subtitle" position={Position.Left} className="workflow-srt-port" aria-label="Masukan SRT" />}
  </div>
}
const nodeTypes = { workflow: GraphNode }

function runDuration(ms: number) {
  return ms < 1000 ? '00:00:00' : mediaDuration(ms / 1000)
}

function WorkflowDurationBadge({ run }: { run: WorkflowRun }) {
  const timing = workflowProcessingTime(run)
  if (!timing) return null
  const { completedMs, activeStartedAt } = timing
  if (activeStartedAt != null) {
    return <Badge variant="outline" className="workflow-card-duration">
      Durasi <ElapsedDuration key={activeStartedAt} startedAt={activeStartedAt} format={ms => runDuration((completedMs ?? 0) + ms)} />
    </Badge>
  }
  if ((run.status === 'done' || run.status === 'failed') && completedMs != null) {
    return <Badge variant="outline" className="workflow-card-duration">Durasi {runDuration(completedMs)}</Badge>
  }
  return null
}

function WorkflowResultLink({ path, children }: { path: string; children: ReactNode }) {
  const url = jobFileURL(path, location.href)
  return <Button asChild variant="outline" size="sm"><a href={url} onClick={event => {
    if (event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return
    event.preventDefault()
    navigate(url)
  }}><HugeiconsIcon icon={FolderOpenIcon} aria-hidden="true" />{children}</a></Button>
}

function WorkflowCardResults({ outputs }: { outputs: string[] }) {
  const folders = new Set(outputs.map(path => path.slice(0, Math.max(0, path.lastIndexOf('/')))))
  return <div className="workflow-card-progress workflow-card-results">
    <strong>{outputs.length ? `${outputs.length} file hasil` : 'Run selesai'}</strong>
    {outputs.length > 0 && <span title={outputs[0]}>{outputs[0].split('/').at(-1)}{outputs.length > 1 && ` +${outputs.length - 1} lainnya`}</span>}
    {folders.size === 1 && <WorkflowResultLink path={outputs[0]}>Buka hasil</WorkflowResultLink>}
    {folders.size > 1 && <Dialog.Root>
      <Dialog.Trigger asChild><Button variant="outline" size="sm"><HugeiconsIcon icon={FolderOpenIcon} aria-hidden="true" />Buka hasil</Button></Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="file-dialog-overlay" />
        <Dialog.Content className="file-dialog workflow-run" aria-describedby={undefined}>
          <Dialog.Title>File hasil</Dialog.Title>
          <ul className="workflow-run-list">{outputs.map(path => {
            const parts = path.split('/')
            const name = parts.pop()
            return <li key={path} className="workflow-run-row">
              <div className="workflow-result-path"><strong>{name}</strong><span>{['Downloads', ...parts].join('/')}</span></div>
              <WorkflowResultLink path={path}>Buka di Files</WorkflowResultLink>
            </li>
          })}</ul>
          <div className="file-dialog-actions"><Dialog.Close asChild><Button variant="outline">Tutup</Button></Dialog.Close></div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>}
  </div>
}

function WorkflowCardProgress({ run }: { run: WorkflowRun }) {
  const nodes = workflowRunNodes(run)
  const { edges } = run.definition
  if (run.status === 'done') return <WorkflowCardResults outputs={run.outputs ?? []} />
  const running = run.status === 'running'
  const current = running ? nodes.find(node => {
    const status = run.steps[node.id]?.status
    return status === 'submitting' || status === 'running'
  }) ?? nodes.find(node => !run.steps[node.id] &&
    edges.every(edge => edge.target !== node.id || run.steps[edge.source]?.status === 'done')) :
    nodes.find(node => node.id === run.failedNode)
  if (!current) return null
  const step = run.steps[current.id]
  const waitingLabel = step?.jobStatus?.toLowerCase() === 'queued'
    ? `Menunggu giliran di antrean ${workflowLabels[current.kind]}`
    : 'Menunggu penjadwalan'
  return <div className="workflow-card-progress" aria-label="Tahap pipeline">
    <strong>{workflowLabels[current.kind]}</strong>
    <WorkflowNodeStatus step={step} queued={running} waitingLabel={waitingLabel} />
  </div>
}

function WorkflowCardMenuItems({ record, context = false, copying, onEdit, onCopy, onDelete }: {
  record: WorkflowRecord
  context?: boolean
  copying: boolean
  onEdit: () => void
  onCopy: () => void
  onDelete: () => void
}) {
  const Item = context ? ContextMenu.Item : DropdownMenuItem
  const running = record.run?.status === 'running'
  return <>
    <Item asChild><a href={`#pipeline?id=${encodeURIComponent(record.id)}`}><HugeiconsIcon icon={FolderOpenIcon} size={16} aria-hidden="true" />Open</a></Item>
    <Item disabled={running} onSelect={onEdit}><HugeiconsIcon icon={Edit02Icon} size={16} aria-hidden="true" />Edit</Item>
    <Item disabled={copying} onSelect={onCopy}><HugeiconsIcon icon={Copy01Icon} size={16} aria-hidden="true" />Copy Pipeline</Item>
    <Item disabled={running} onSelect={onDelete} className="text-destructive" data-variant="destructive"><HugeiconsIcon icon={Delete02Icon} size={16} aria-hidden="true" />Delete</Item>
  </>
}

function WorkflowList() {
  const [records, setRecords] = useState<WorkflowRecord[] | null>(null)
  const [error, setError] = useState('')
  const [search, setSearch] = useState('')
  const [hideCompleted, setHideCompleted] = useHideCompleted('pipeline')
  const [preset, setPreset] = useState<string>(defaultWorkflowPreset)
  const [revision, setRevision] = useState(0)
  const [action, setAction] = useState<{ type: 'edit' | 'delete'; record: WorkflowRecord } | null>(null)
  const [name, setName] = useState('')
  const [saving, setSaving] = useState(false)
  const [editError, setEditError] = useState('')
  const [copying, setCopying] = useState(false)
  const [copyError, setCopyError] = useState('')
  const returnFocus = useRef<HTMLElement>(null)
  const newWorkflow = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    const controller = new AbortController()
    let timer: number
    async function load() {
      try {
        const result = await workflowRequest<WorkflowRecord[]>('', 'GET', undefined, controller.signal)
        if (!controller.signal.aborted) { setRecords(result); setError('') }
      } catch (error) {
        if (!controller.signal.aborted) setError((error as Error).message)
      }
      if (!controller.signal.aborted) timer = window.setTimeout(load, 5000)
    }
    void load()
    return () => { controller.abort(); clearTimeout(timer) }
  }, [revision])
  async function rename(record: WorkflowRecord) {
    setSaving(true); setEditError('')
    try {
      const updated = await workflowRequest<WorkflowRecord>(`/${encodeURIComponent(record.id)}`, 'PUT', {
        version: record.version, definition: { ...record.definition, name: name.trim() },
      })
      setRecords(items => items?.map(item => item.id === updated.id ? updated : item) ?? null)
      setRevision(count => count + 1)
      setAction(null)
    } catch (error) {
      setEditError((error as Error).message)
    } finally {
      setSaving(false)
    }
  }
  async function copyWorkflow(record: WorkflowRecord) {
    setCopying(true)
    setCopyError('')
    const suffix = ' (Copy)'
    const name = Array.from(record.definition.name).slice(0, 60 - suffix.length).join('').trimEnd() + suffix
    try {
      const copy = await workflowRequest<WorkflowRecord>('', 'POST', { version: 0, definition: { ...record.definition, name } })
      setRecords(items => [copy, ...(items ?? []).filter(item => item.id !== copy.id)])
      setSearch(value => copy.definition.name.toLocaleLowerCase().includes(value.trim().toLocaleLowerCase()) ? value : '')
      setRevision(count => count + 1)
    } catch (error) {
      setCopyError((error as Error).message)
    } finally {
      setCopying(false)
    }
  }
  function openAction(type: 'edit' | 'delete', record: WorkflowRecord) {
    returnFocus.current = document.getElementById(`workflow-menu-${record.id}`)
    setName(record.definition.name); setEditError(''); setAction({ type, record })
  }
  const query = search.trim().toLocaleLowerCase()
  const matches = records?.filter(record => record.definition.name.toLocaleLowerCase().includes(query))
  const visible = hideCompleted ? matches?.filter(record => record.run?.status !== 'done') : matches
  const completedHidden = !!matches?.length && visible?.length === 0
  return <section aria-labelledby="workflow-list-heading">
    <header className="workflow-list-header">
      <div>
        <h2 id="workflow-list-heading">Daftar pipeline</h2>
        {!!records?.length && <p role="status">{visible?.length !== records.length ? `${visible?.length} dari ` : ''}{records.length} pipeline</p>}
      </div>
      <div className="workflow-list-actions">
        {!!records?.length && <HideCompletedCheckbox checked={hideCompleted} onChange={setHideCompleted} />}
        {!!records?.length && <div className="workflow-search">
          <HugeiconsIcon icon={Search01Icon} size={16} aria-hidden="true" />
          <Input type="search" aria-label="Cari pipeline" placeholder="Cari pipeline…" value={search} onChange={event => setSearch(event.target.value)} />
        </div>}
        <MediaPicker value="" label="Pilih video sumber" accepts={isCompressVideo}
          trigger={<Button ref={newWorkflow} onClick={() => setPreset(defaultWorkflowPreset)}><HugeiconsIcon icon={Add01Icon} aria-hidden="true" />Pipeline baru</Button>}
          onChoose={source => navigate(newWorkflowURL(source, preset))}>
          <WorkflowPresetSelect value={preset} onChange={setPreset} />
        </MediaPicker>
      </div>
    </header>
    {error && <p role="alert" className="text-destructive">{error}</p>}
    {copyError && <p role="alert" className="text-destructive">{copyError}</p>}
    {!records && !error && <WorkflowListSkeleton />}
    {visible?.length === 0 && <div className="workflow-list-empty">
      <span className="app-icon"><HugeiconsIcon icon={query ? Search01Icon : GitBranchIcon} size={20} aria-hidden="true" /></span>
      <h3>{completedHidden ? 'Pipeline selesai disembunyikan' : query ? 'Pipeline tidak ditemukan' : 'Belum ada pipeline'}</h3>
      <p>{completedHidden ? 'Nonaktifkan filter untuk menampilkannya kembali.' : query ? 'Coba kata kunci lain.' : 'Buat pipeline untuk menyusun langkah pemrosesan media.'}</p>
    </div>}
    {!!visible?.length && <ul className="workflow-list">{visible.map(record => {
      const menu = {
        record, copying,
        onEdit: () => openAction('edit', record),
        onCopy: () => void copyWorkflow(record),
        onDelete: () => openAction('delete', record),
      }
      return <ContextMenu.Root key={record.id}>
        <ContextMenu.Trigger asChild>
          <li className="workflow-list-card">
            <div className="workflow-card-head">
              <span className="app-icon"><HugeiconsIcon icon={GitBranchIcon} aria-hidden="true" size={18} /></span>
              <h3><a href={`#pipeline?id=${encodeURIComponent(record.id)}`} className="workflow-card-link">{record.definition.name}</a></h3>
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button id={`workflow-menu-${record.id}`} className="workflow-card-menu" variant="ghost" size="icon-sm" aria-label={`Aksi untuk ${record.definition.name}`}>
                    <HugeiconsIcon icon={MoreVerticalIcon} aria-hidden="true" />
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end" onCloseAutoFocus={event => { if (action) event.preventDefault() }}>
                  <WorkflowCardMenuItems {...menu} />
                </DropdownMenuContent>
              </DropdownMenu>
            </div>
            <div className="workflow-card-meta">
              <div><span>Run terakhir</span>
                {record.run ? <time dateTime={new Date(record.run.startedAt).toISOString()}>{dayTime.format(record.run.startedAt)}</time> : <p>Belum pernah dijalankan</p>}
              </div>
              {record.run && <Badge variant="outline" className="workflow-status-badge" data-status={record.run.status}>{workflowStatus[record.run.status]}</Badge>}
            </div>
            {record.run && <WorkflowCardProgress run={record.run} />}
            <div className="workflow-card-footer">
              <Badge variant="outline">
                {record.run?.status === 'running'
                  ? `${workflowRunNodes(record.run).filter(node => record.run?.steps[node.id]?.status === 'done').length} dari ${workflowRunNodes(record.run).length} node selesai`
                  : `${record.definition.nodes?.length ?? 0} node`}
              </Badge>
              {!record.run && <Badge variant="outline">Draf</Badge>}
              {record.run && <WorkflowDurationBadge run={record.run} />}
            </div>
          </li>
        </ContextMenu.Trigger>
        <ContextMenu.Portal>
          <ContextMenu.Content className="file-context" collisionPadding={8} onCloseAutoFocus={event => { if (action) event.preventDefault() }}>
            <WorkflowCardMenuItems {...menu} context />
          </ContextMenu.Content>
        </ContextMenu.Portal>
      </ContextMenu.Root>
    })}</ul>}
    <Dialog.Root open={action?.type === 'edit'} onOpenChange={open => { if (!open && !saving) setAction(null) }}>
      <Dialog.Portal>
        <Dialog.Overlay className="file-dialog-overlay" />
        <Dialog.Content className="file-dialog" aria-describedby={undefined} onCloseAutoFocus={event => {
          event.preventDefault()
          const target = returnFocus.current?.isConnected ? returnFocus.current : newWorkflow.current
          target?.focus()
        }}>
          <Dialog.Title>Ubah nama pipeline</Dialog.Title>
          {action?.type === 'edit' && <form onSubmit={event => {
            event.preventDefault()
            if (!saving && name.trim() && name.trim() !== action.record.definition.name) void rename(action.record)
          }}>
            <label htmlFor="workflow-rename">Nama pipeline</label>
            <Input id="workflow-rename" value={name} maxLength={60} required disabled={saving} onChange={event => setName(event.target.value)} />
            {editError && <p role="alert" className="text-destructive">{editError}</p>}
            <div className="file-dialog-actions">
              <Dialog.Close asChild><Button type="button" variant="outline" disabled={saving}>Batal</Button></Dialog.Close>
              <Button type="submit" disabled={saving || !name.trim() || name.trim() === action.record.definition.name}>Simpan</Button>
            </div>
          </form>}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
    <ConfirmDialog returnFocus={returnFocus} onOpenChange={open => { if (!open) setAction(null) }}
      pending={action?.type === 'delete' ? {
        title: 'Hapus pipeline?',
        description: `“${action.record.definition.name}” dan catatan run pipeline akan dihapus. File sumber dan hasil tetap tersimpan.`,
        confirmLabel: 'Hapus pipeline',
        onConfirm: async () => {
          const { id, version } = action.record
          await workflowRequest(`/${encodeURIComponent(id)}?${new URLSearchParams({ version: String(version) })}`, 'DELETE')
          returnFocus.current = newWorkflow.current
          setRecords(items => items?.filter(item => item.id !== id) ?? null)
          setRevision(count => count + 1)
        },
      } : null} />
  </section>
}

function WorkflowActionTooltip({ label, children }: { label: string; children: ReactNode }) {
  return <Tooltip.Provider delayDuration={300}>
    <Tooltip.Root>
      <Tooltip.Trigger asChild><span className="inline-flex">{children}</span></Tooltip.Trigger>
      <Tooltip.Portal>
        <Tooltip.Content className="workflow-action-tooltip" side="bottom" sideOffset={6}>{label}</Tooltip.Content>
      </Tooltip.Portal>
    </Tooltip.Root>
  </Tooltip.Provider>
}

function WorkflowDetail({ initial, onNameChange }: { initial: WorkflowRecord; onNameChange: (name: string) => void }) {
  const [record, setRecord] = useState(initial)
  const [name, setName] = useState(initial.definition.name)
  useEffect(() => { onNameChange(name.trim() || 'Pipeline baru') }, [name, onNameChange])
  const [nodes, setNodes, onNodesChange] = useNodesState(makeNodes(initial.definition))
  const [edges, setEdges, onEdgesChange] = useEdgesState(makeEdges(initial.definition))
  const [inputBitrates, setInputBitrates] = useState<Record<string, number | undefined>>({})
  const onSourceBitrate = useCallback((path: string, bitrate?: number) => {
    setInputBitrates(current => current[path] === bitrate ? current : { ...current, [path]: bitrate })
  }, [])
  const [selectedId, setSelectedId] = useState<string>()
  const [busy, setBusy] = useState(false)
  const [showSavedToast, setShowSavedToast] = useState(false)
  const [error, setError] = useState('')
  const [nodeError, setNodeError] = useState<{ id: string; message: string }>()
  const [retryError, setRetryError] = useState('')
  const [pollError, setPollError] = useState('')
  const [savedDefinition, setSavedDefinition] = useState(() => serializeDefinition(initial.definition))
  const canvas = useRef<HTMLDivElement>(null)
  const contextPoint = useRef<{ x: number; y: number } | undefined>(undefined)
  const flow = useReactFlow<CanvasNode>()
  const mobile = useSyncExternalStore(onCompactChange, () => matchMedia(compact).matches)
  const selected = nodes.find(node => node.id === selectedId)
  const run = record.run
  const running = run?.status === 'running'
  const selectedStep = selected ? run?.steps[selected.id] : undefined
  const selectedRunning = !!(selected && running && (!run?.target || run.target === selected.id))
  const runNodes = run ? workflowRunNodes(run) : []
  const terminalStep = selectedStep?.status === 'done' || selectedStep?.status === 'failed' || selectedStep?.status === 'blocked'
  const previousNodeId = selected && run?.definition.edges.find(edge => edge.target === selected.id && edge.port === 'video')?.source
  const previousVideo = previousNodeId ? run?.steps[previousNodeId]?.video : undefined
  const readOnly = busy || running
  const definition: WorkflowDefinition = {
    name: name.trim(),
    nodes: nodes.map(({ id, position, data }) => ({ id, position, kind: data.kind, settings: data.settings })),
    edges: edges.map(({ source, target, sourceHandle }) => ({ source, target, port: sourceHandle === 'subtitle' ? 'subtitle' : 'video' })),
  }
  const changed = serializeDefinition(definition) !== savedDefinition
  const sourcePath = definition.nodes.find(node => node.kind === 'input' && node.settings.path)?.settings.path
  function originalBitrate(id: string) {
    const visited = new Set<string>()
    let node = nodes.find(item => item.id === id)
    while (node && !visited.has(node.id)) {
      if (node.data.kind === 'input') return inputBitrates[node.data.settings.path ?? '']
      visited.add(node.id)
      const source = edges.find(edge => edge.target === node?.id && edge.targetHandle === 'video')?.source
      node = nodes.find(item => item.id === source)
    }
  }
  const retryable = record.run?.status === 'failed' && !changed &&
    JSON.stringify(record.definition.nodes) === JSON.stringify(record.run.definition.nodes) &&
    JSON.stringify(record.definition.edges) === JSON.stringify(record.run.definition.edges)
  const results = run?.outputs ?? Object.values(run?.steps ?? {}).flatMap(step => step.outputs ?? [])
  useEffect(() => {
    if (!running) return
    const controller = new AbortController()
    let timer: number
    async function refresh() {
      try {
        const updated = await workflowRequest<WorkflowRecord>(`/${record.id}`, 'GET', undefined, controller.signal)
        if (!controller.signal.aborted) {
          setRecord(updated); setPollError('')
          if (updated.run?.status !== 'running') return
        }
      } catch (error) {
        if (!controller.signal.aborted) setPollError((error as Error).message)
      }
      if (!controller.signal.aborted) timer = window.setTimeout(refresh, 2000)
    }
    void refresh()
    return () => { controller.abort(); clearTimeout(timer) }
  }, [record.id, running])

  function addNode(kind: WorkflowKind, at?: { x: number; y: number }) {
    if (readOnly || nodes.length >= 24) return
    const id = globalThis.crypto?.randomUUID?.() ?? `node-${Date.now()}-${Math.random().toString(36).slice(2)}`
    const bounds = canvas.current?.getBoundingClientRect()
    const origin = at ?? (bounds ? flow.screenToFlowPosition({ x: bounds.left + 36, y: bounds.top + 50 + (nodes.length % 3) * 152 }) : { x: 24, y: 24 })
    const position = { ...origin }
    while (nodes.some(node => Math.abs(node.position.x - position.x) < 224 && Math.abs(node.position.y - position.y) < 145)) position.x += 252
    setNodes(items => [...items, { id, type: 'workflow', position, dragHandle: '.workflow-node-card', data: { kind, settings: defaultWorkflowSettings[kind] } }])
    setSelectedId(id)
  }

  function validConnection(connection: Connection | Edge) {
    if (readOnly || connection.source === connection.target || connection.sourceHandle !== connection.targetHandle) return false
    if (edges.some(edge => edge.target === connection.target && edge.targetHandle === connection.targetHandle)) return false
    const reachable = new Set([connection.target])
    for (const from of reachable) {
      if (from === connection.source) return false
      for (const edge of edges) if (edge.source === from) reachable.add(edge.target)
    }
    return true
  }

  function connect(connection: Connection) {
    if (!validConnection(connection)) return
    const port = connection.sourceHandle === 'subtitle' ? 'subtitle' : 'video'
    setEdges(items => [...items, { ...connection, id: `${connection.source}:${connection.target}:${port}`, className: port === 'subtitle' ? 'workflow-srt-edge' : undefined }])
  }

  async function persist(action: 'save' | 'run' | 'retry' | 'run-node', nodeId?: string) {
    setBusy(true);setShowSavedToast(false);setError('');setRetryError('');setNodeError(undefined)
    try {
      let latest = record
      if (!record.id || changed) {
        latest = await workflowRequest<WorkflowRecord>(record.id ? `/${record.id}` : '', record.id ? 'PUT' : 'POST',
          { definition, version: record.version })
        setRecord(latest)
        setSavedDefinition(serializeDefinition(definition))
        if (!record.id) {
          history.replaceState(null, '', `#pipeline?id=${encodeURIComponent(latest.id)}`)
        }
      }
      if (action !== 'save') setRecord(await workflowRequest<WorkflowRecord>(`/${latest.id}/${action}`, 'POST',
        { nodeId, version: latest.version }))
      if (action === 'save') setShowSavedToast(true)
    } catch (error) {
      if (nodeId) setNodeError({ id: nodeId, message: (error as Error).message })
      else if (action === 'retry') setRetryError((error as Error).message)
      else setError((error as Error).message)
    } finally {
      setBusy(false)
    }
  }

  function locateContext(event: MouseEvent<HTMLDivElement>) {
    if (event.defaultPrevented || readOnly) return
    contextPoint.current = flow.screenToFlowPosition({ x: event.clientX, y: event.clientY })
  }

  return <section className="workflow-detail" aria-label="Detail pipeline">
    <header className="workflow-toolbar">
      <div className="workflow-detail-heading">
        <Input className="workflow-detail-name" aria-label="Nama pipeline" maxLength={60} value={name} onChange={event => setName(event.target.value)} disabled={readOnly} />
        <Badge variant="outline" className="workflow-status-badge" data-status={run?.status ?? 'draft'} role="status">
          {run ? workflowStatus[run.status] : 'Draf'}
        </Badge>
      </div>
      <div className="workflow-actions">
        <Button type="button" variant="outline" disabled={!sourcePath} onClick={() => {
          if (!sourcePath) return
          const url = jobFileURL(sourcePath, location.href)
          if (changed || !record.id) window.open(url, '_blank', 'noopener')
          else navigate(url)
        }}>
          <HugeiconsIcon icon={FolderOpenIcon} data-icon="inline-start" aria-hidden="true" />
          Go to File Source
        </Button>
        <Dialog.Root onOpenChange={open => { if (!open) setRetryError('') }}>
          <WorkflowActionTooltip label="Riwayat">
            <Dialog.Trigger asChild>
              <Button type="button" variant="outline" size="icon" aria-label="Riwayat">
                <HugeiconsIcon icon={HistoryIcon} aria-hidden="true" />
              </Button>
            </Dialog.Trigger>
          </WorkflowActionTooltip>
          <Dialog.Portal>
            <Dialog.Overlay className="file-dialog-overlay" />
            <Dialog.Content className="file-dialog workflow-run" aria-describedby={undefined}>
              <header className="workflow-run-header">
                <div>
                  <Dialog.Title>Run terakhir</Dialog.Title>
                  {run && <time dateTime={new Date(run.startedAt).toISOString()}>{dayTime.format(run.startedAt)}</time>}
                </div>
                {run && <Badge variant="outline" className="workflow-status-badge" data-status={run.status}>{workflowStatus[run.status]}</Badge>}
              </header>
              {run ? <>
                <section aria-label="Tahap pipeline">
                  <div className="workflow-run-section-heading">
                    <h3>{run.target ? 'Run satu node' : 'Tahap pipeline'}</h3>
                    <span role="status">{runNodes.filter(node => run.steps[node.id]?.status === 'done').length} dari {runNodes.length} selesai</span>
                  </div>
                  <ul className="workflow-run-list">
                    {runNodes.map(({ id, kind }) => {
                      const step = run.steps[id]
                      return <li key={id} data-kind={kind}>
                        <div className="workflow-run-row">
                          <span className="app-icon"><HugeiconsIcon icon={workflowIcons[kind]} size={16} aria-hidden="true" /></span>
                          <strong>{workflowLabels[kind]}</strong>
                          <WorkflowNodeStatus step={step} queued={running} idleLabel="Belum dijalankan" />
                        </div>
                        {step?.error && <p className="workflow-run-step-error text-destructive">{step.error}</p>}
                      </li>
                    })}
                  </ul>
                </section>
                {results.length > 0 && <section aria-label="File hasil">
                  <div className="workflow-run-section-heading"><h3>File hasil</h3></div>
                  <ul className="workflow-run-list">{results.map(path => <li key={path} className="workflow-run-row">
                    <span title={path}>{path.split('/').at(-1)}</span>
                    <Button asChild variant="ghost" size="sm"><a href={`/api/files/download?${new URLSearchParams({ path })}`}>
                      <HugeiconsIcon icon={Download04Icon} aria-hidden="true" />Unduh
                    </a></Button>
                  </li>)}</ul>
                </section>}
                {retryError && <p className="text-destructive" role="alert">{retryError}</p>}
              </> : <p>Pipeline belum pernah dijalankan.</p>}
              <div className="file-dialog-actions">
                <Dialog.Close asChild><Button variant="outline">Tutup</Button></Dialog.Close>
                {retryable && <Button disabled={busy} onClick={() => void persist('retry')}>{busy ? 'Memulai…' : run?.target ? 'Coba lagi node' : 'Lanjutkan dari node gagal'}</Button>}
              </div>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>
        <WorkflowActionTooltip label="Simpan">
          <Button type="button" variant="outline" size="icon" aria-label="Simpan"
            disabled={readOnly || !name.trim() || (!!record.id && !changed)} onClick={() => void persist('save')}>
            <HugeiconsIcon icon={FloppyDiskIcon} aria-hidden="true" />
          </Button>
        </WorkflowActionTooltip>
        <WorkflowActionTooltip label="Jalankan">
          <Button type="button" size="icon" aria-label="Jalankan"
            disabled={readOnly || !name.trim() || !nodes.length} onClick={() => void persist('run')}>
            <HugeiconsIcon icon={PlayIcon} aria-hidden="true" />
          </Button>
        </WorkflowActionTooltip>
      </div>
    </header>
    {(error || pollError) && <p className="workflow-message text-destructive" role="alert">{error || pollError}</p>}
    <Toast.Provider duration={4000} label="Notifikasi">
      <Toast.Root className="workflow-toast" type="foreground" open={showSavedToast} onOpenChange={setShowSavedToast}>
        <HugeiconsIcon icon={CheckmarkCircle02Icon} size={17} className="workflow-toast-icon" aria-hidden="true" />
        <Toast.Title>Pipeline tersimpan.</Toast.Title>
        <Toast.Close asChild><Button variant="ghost" size="icon-sm" aria-label="Tutup notifikasi"><HugeiconsIcon icon={Cancel01Icon} aria-hidden="true" /></Button></Toast.Close>
      </Toast.Root>
      <Toast.Viewport className="workflow-toast-viewport" label="Notifikasi ({hotkey})" />
    </Toast.Provider>
    <Dialog.Root open={!!selected} modal={mobile} onOpenChange={open => { if (!open) setSelectedId(undefined) }}>
      <div className="workflow-editor" data-inspector={!!selected || undefined}>
        <ContextMenu.Root>
          <ContextMenu.Trigger asChild disabled={readOnly} onContextMenu={locateContext}>
            <div className="workflow-canvas" ref={canvas}>
              <ReactFlow nodes={nodes.map(node => ({ ...node, data: {
                ...node.data,
                step: run?.steps[node.id],
                queued: running && (!run?.target || run.target === node.id) && !run?.steps[node.id],
                sourceBitrate: node.data.kind === 'compress' ? originalBitrate(node.id) : undefined,
                onSourceBitrate: node.data.kind === 'input' ? onSourceBitrate : undefined,
              } }))}
                edges={edges} nodeTypes={nodeTypes} nodesDraggable={!readOnly} nodesConnectable={!readOnly}
                deleteKeyCode={readOnly ? null : ['Backspace', 'Delete']}
                onNodesChange={onNodesChange} onEdgesChange={onEdgesChange} onConnect={connect} isValidConnection={validConnection}
                onNodeClick={(_, node) => setSelectedId(node.id)}
                onPaneClick={() => setSelectedId(undefined)}
                onNodeContextMenu={event => event.preventDefault()} fitView={nodes.length > 0} fitViewOptions={{ maxZoom: 1.1, padding: 0.16 }} minZoom={0.2}
                proOptions={{ hideAttribution: true }}>
                <Background gap={16} size={1} />
                <Controls showInteractive={false} />
              </ReactFlow>
              <div className="workflow-add">
                <DropdownMenu>
                  <DropdownMenuTrigger asChild><Button variant="outline" size="sm" disabled={readOnly || nodes.length >= 24}><HugeiconsIcon icon={Add01Icon} aria-hidden="true" />Tambah node</Button></DropdownMenuTrigger>
                  <DropdownMenuContent className="min-w-44">
                    {workflowKinds.map(kind => <DropdownMenuItem key={kind} onSelect={() => addNode(kind)}>
                      <HugeiconsIcon icon={workflowIcons[kind]} aria-hidden="true" />{workflowLabels[kind]}
                    </DropdownMenuItem>)}
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
              {!nodes.length && <div className="workflow-canvas-empty"><strong>Kanvas kosong</strong><span>Klik kanan atau pilih Tambah node.</span></div>}
            </div>
          </ContextMenu.Trigger>
          <ContextMenu.Portal>
            <ContextMenu.Content className="file-context workflow-menu" collisionPadding={8}>
              <ContextMenu.Label className="file-context-label">Tambah node</ContextMenu.Label>
              {workflowKinds.map(kind => <ContextMenu.Item key={kind} disabled={nodes.length >= 24} onSelect={() => addNode(kind, contextPoint.current)}>
                <HugeiconsIcon icon={workflowIcons[kind]} size={16} aria-hidden="true" />{workflowLabels[kind]}
              </ContextMenu.Item>)}
            </ContextMenu.Content>
          </ContextMenu.Portal>
        </ContextMenu.Root>
        {selected && <>
          <Dialog.Overlay className="file-dialog-overlay" />
          <Dialog.Content className="workflow-inspector" aria-describedby={undefined}
            onInteractOutside={event => { if (!mobile) event.preventDefault() }}
            onOpenAutoFocus={event => { if (!mobile) event.preventDefault() }}>
            <header className="workflow-inspector-head">
              <span className="app-icon" data-kind={selected.data.kind}><HugeiconsIcon icon={workflowIcons[selected.data.kind]} size={17} aria-hidden="true" /></span>
              <div><Dialog.Title>{workflowLabels[selected.data.kind]}</Dialog.Title></div>
              {selected.data.kind !== 'input' && selected.data.kind !== 'sink' &&
                <WorkflowActionTooltip label="Jalankan node ini">
                  <Button variant="outline" size="icon-sm" aria-label="Jalankan node ini"
                    disabled={readOnly || !name.trim()} onClick={() => void persist('run-node', selected.id)}>
                    <HugeiconsIcon icon={PlayIcon} aria-hidden="true" />
                  </Button>
                </WorkflowActionTooltip>}
              <Dialog.Close asChild><Button variant="ghost" size="icon" aria-label="Tutup panel node"><HugeiconsIcon icon={Cancel01Icon} aria-hidden="true" /></Button></Dialog.Close>
            </header>
            {nodeError?.id === selected.id && <p className="workflow-message text-destructive" role="alert">{nodeError.message}</p>}
            <Tabs.Root key={`${selected.id}:${terminalStep}:${run?.target === selected.id && running}`} defaultValue={selectedStep || selectedRunning ? 'output' : 'settings'}>
              <Tabs.List className="workflow-inspector-tabs" aria-label="Panel node">
                <Tabs.Trigger value="settings">Settings</Tabs.Trigger>
                <Tabs.Trigger value="output">Output &amp; preview</Tabs.Trigger>
              </Tabs.List>
              <Tabs.Content value="settings" className="workflow-inspector-panel">
                <WorkflowNodeSettings node={{ id: selected.id, position: selected.position, kind: selected.data.kind, settings: selected.data.settings }}
                  disabled={readOnly} onChange={settings => setNodes(items =>
                    items.map(node => node.id === selected.id ? { ...node, data: { ...node.data, settings } } : node))} />
                <Button variant="ghost" size="sm" className="text-destructive" disabled={readOnly} onClick={() => {
                  setNodes(items => items.filter(node => node.id !== selected.id))
                  setEdges(items => items.filter(edge => edge.source !== selected.id && edge.target !== selected.id))
                  setSelectedId(undefined)
                }}>Hapus node</Button>
              </Tabs.Content>
              <Tabs.Content value="output" className="workflow-inspector-panel">
                <WorkflowNodeOutput kind={selected.data.kind} source={selected.data.settings.path}
                  previousVideo={previousVideo} step={selectedStep} queued={selectedRunning} busy={busy}
                  onResume={retryable && !run?.target && run?.failedNode === selected.id ? () => void persist('retry', selected.id) : undefined} />
              </Tabs.Content>
            </Tabs.Root>
          </Dialog.Content>
        </>}
      </div>
    </Dialog.Root>
  </section>
}

function LoadWorkflow({ id, source, onNameChange }: { id: string; source?: string; onNameChange: (name: string) => void }) {
  const [record, setRecord] = useState<WorkflowRecord | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    const controller = new AbortController()
    workflowRequest<WorkflowRecord>(`/${encodeURIComponent(id)}`, 'GET', undefined, controller.signal)
      .then(setRecord).catch(error => { if (!controller.signal.aborted) setError(error.message) })
    return () => controller.abort()
  }, [id])
  if (error) return <><p role="alert" className="text-destructive">{error}</p><a href="#pipeline">Kembali ke daftar</a></>
  return record ? <ReactFlowProvider><WorkflowDetail initial={source ? newWorkflow(source, record.definition) : record} onNameChange={onNameChange} /></ReactFlowProvider> : <WorkflowDetailSkeleton />
}

export default function WorkflowPage({ query, onNameChange }: { query: string; onNameChange: (name: string) => void }) {
  const params = new URLSearchParams(query)
  const id = params.get('id')
  if (id) return <LoadWorkflow id={id} onNameChange={onNameChange} />
  const source = params.get('source')
  if (!params.has('new') || !source || !isCompressVideo(source)) return <WorkflowList />
  const preset = params.get('preset') || defaultWorkflowPreset
  const definition = workflowPresetDefinition(preset)
  if (!definition) return <LoadWorkflow key={preset} id={preset} source={source} onNameChange={onNameChange} />
  return <ReactFlowProvider key={query}><WorkflowDetail initial={newWorkflow(source, definition)} onNameChange={onNameChange} /></ReactFlowProvider>
}

function newWorkflow(source: string, preset: WorkflowDefinition): WorkflowRecord {
  const basename = source.split('/').at(-1)!.replace(/\.[^.]+$/, '').trim()
  const name = Array.from(basename).slice(0, 60).join('') || 'Pipeline baru'
  const nodes: WorkflowNode[] = (preset.nodes ?? []).filter(node => node.kind !== 'sink').map(node =>
    node.kind === 'input' ? { ...node, settings: { path: source } } : node)
  if (!nodes.some(node => node.kind === 'input')) nodes.unshift({ id: 'input-source', kind: 'input', position: { x: 0, y: 0 }, settings: { path: source } })
  const ids = new Set(nodes.map(node => node.id))
  const edges = (preset.edges ?? []).filter(edge => ids.has(edge.source) && ids.has(edge.target))
  return { id: '', version: 0, definition: { name, nodes, edges } }
}
