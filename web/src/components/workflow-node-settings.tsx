import { ComparisonLoading, VideoLoading } from '@/components/media-loading'
import { lazy, Suspense, useEffect, useRef, useState } from 'react'
import { Download04Icon, File01Icon, LayoutTwoColumnIcon, PlayIcon, ViewIcon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { Dialog } from 'radix-ui'
import { JobLog } from '@/components/job-log-page'
import { JobTiming } from '@/components/job-timing'
import { MediaMetadata } from '@/components/media-metadata'
import { MediaPicker } from '@/components/media-picker'
import { SubtitleViewer } from '@/components/subtitle-viewer'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { CompressionPresetDialog } from '@/components/compression-preset-dialog'
import { builtinCompressionPresets, isCompressVideo } from '@/lib/compression'
import type { CompressionPreset } from '@/lib/compression'
import { kiyoProgressLabels } from '@/lib/kiyo-progress'
import { videoType } from '@/lib/subtitles'
import type { WorkflowKind, WorkflowNode, WorkflowSettings, WorkflowStep } from '@/lib/workflow'
import { workflowStatus, workflowStepActive } from '@/lib/workflow'

const VideoPreview = lazy(() => import('@/components/video-preview').then(module => ({ default: module.VideoPreview })))
const VideoComparison = lazy(() => import('@/components/video-comparison').then(module => ({ default: module.VideoComparison })))

const jobPhases: Record<string, string> = {
  uploading: 'Mengunggah', processing: 'Memproses subtitle', muxing: 'Menanam subtitle', RUNNING: 'Mengompres video',
  PRE_PROCESSING: 'Persiapan', POST_PROCESSING: 'Menyimpan',
}

export function WorkflowNodeStatus({ step, queued = false, idleLabel = 'Siap', waitingLabel = 'Menunggu' }: {
  step?: WorkflowStep; queued?: boolean; idleLabel?: string; waitingLabel?: string
}) {
  const jobStatus = step?.jobStatus?.toLowerCase()
  const waiting = !step ? queued : step.status === 'running' && jobStatus === 'queued'
  const cancelled = step?.status === 'failed' && (
    jobStatus === 'cancelled' || jobStatus === 'done_cancelled' || jobStatus === 'done_canceled' ||
    /^Job berhenti dengan status (?:DONE_)?cancell?ed\.$/i.test(step.error ?? '')
  )
  const active = workflowStepActive(step)
  const percent = active ? step?.progress : undefined
  const phase = active ? kiyoProgressLabels[step?.phase ?? ''] ?? jobPhases[step?.phase ?? ''] ?? jobPhases[step?.jobStatus ?? ''] : undefined
  const label = cancelled ? 'Dibatalkan' : waiting ? waitingLabel : phase ?? (step ? workflowStatus[step.status] : idleLabel)
  return <div className="workflow-node-status" data-status={step?.status}>
    <div className="workflow-status-line">
      <span className="workflow-status-mark" aria-hidden="true" />
      <span>{label}</span>
      {percent !== undefined && <span className="workflow-progress-value">{Math.round(percent)}%</span>}
    </div>
    {active && <div className="workflow-progress-track" role="progressbar" aria-label={label}
      aria-valuenow={percent === undefined ? undefined : Math.round(percent)} data-indeterminate={percent === undefined || undefined}>
      <span style={percent === undefined ? undefined : { width: percent + '%' }} />
    </div>}
  </div>
}

export function WorkflowNodeTiming({ step, compact }: { step?: WorkflowStep; compact?: boolean }) {
  if (!step || (!step.startedAt && !step.finishedAt && (step.status === 'running' || step.status === 'submitting'))) return null
  const { startedAt, finishedAt } = step
  const durationMs = startedAt != null && finishedAt != null && finishedAt >= startedAt ? finishedAt - startedAt : undefined
  return <JobTiming compact={compact} job={{ startedAt, finishedAt, durationMs, status: workflowStepActive(step) ? 'running' : step.status === 'running' ? 'queued' : step.status }} />
}

export function WorkflowNodeSettings({ node, onChange, disabled }: {
  node: WorkflowNode
  onChange: (settings: WorkflowSettings) => void
  disabled: boolean
}) {
  const [presets, setPresets] = useState<CompressionPreset[]>([])
  const [presetError, setPresetError] = useState(false)
  const [preferredPresetID, setPreferredPresetID] = useState('')
  const settings = node.settings
  const change = (patch: WorkflowSettings) => onChange({ ...settings, ...patch })
  useEffect(() => {
    if (node.kind !== 'compress') return
    const controller = new AbortController()
    fetch('/api/compress/presets', { signal: controller.signal, cache: 'no-store' })
      .then(response => {
        if (!response.ok) throw new Error()
        return response.json() as Promise<CompressionPreset[]>
      }).then(setPresets).catch(() => { if (!controller.signal.aborted) setPresetError(true) })
    return () => controller.abort()
  }, [node.kind])
  const available = [...builtinCompressionPresets, ...presets]
  const compression = settings.compression ?? builtinCompressionPresets[1].options
  const matches = available.filter(({ options }) =>
    (options.engine ?? 'gpu') === (compression.engine ?? 'gpu') &&
    (options.container ?? 'mp4') === (compression.container ?? 'mp4') &&
    (options.targetSizeMB ?? 0) === (compression.targetSizeMB ?? 0) &&
    options.codec === compression.codec && options.mode === compression.mode &&
    options.quality === compression.quality && options.videoBitrate === compression.videoBitrate &&
    options.resolution === compression.resolution && options.fps === compression.fps &&
    options.audioBitrate === compression.audioBitrate)
  const selection = matches.find(preset => preset.id === preferredPresetID)?.id ?? matches[0]?.id ?? ''
  return <div className="workflow-fields">
    {node.kind === 'input' && <>
      <label htmlFor="workflow-input">Video dari Downloads</label>
      <MediaPicker id="workflow-input" value={settings.path ?? ''} label="Pilih video" accepts={isCompressVideo}
        disabled={disabled} showVideoSummary={false} onChoose={path => change({ path })} />
    </>}
    {node.kind === 'kiyo' && <>
      <label>Model<select value={settings.model} disabled={disabled} onChange={event => change({ model: event.target.value })}>
        <option value="kiyo-ltx-v1.2">Kiyo LTX v1.2</option><option value="kiyo-ltx-v1">Kiyo LTX v1</option><option value="kiyo-v4">Kiyo v4</option>
      </select></label>
      <label>Sensitivitas<select value={settings.sensitivity} disabled={disabled} onChange={event => change({ sensitivity: event.target.value })}>
        <option value="low">Rendah</option><option value="normal">Normal</option><option value="high">Tinggi</option>
      </select></label>
      <label className="workflow-check"><input type="checkbox" checked={!!settings.max1080} disabled={disabled} onChange={event => change({ max1080: event.target.checked })} /> Batasi output ke 1080p</label>
      <label className="workflow-check"><input type="checkbox" checked={settings.skipCheck ?? true} disabled={disabled} onChange={event => change({ skipCheck: event.target.checked })} /> Lewati pemeriksaan awal</label>
    </>}
    {node.kind === 'compress' && <>
      <label>Preset Compress<select value={selection} disabled={disabled} onChange={event => {
        const preset = available.find(item => item.id === event.target.value)
        if (preset) {
          setPreferredPresetID(preset.id)
          change({ compression: preset.options })
        }
      }}>
        {!selection && <option value="" disabled>Pengaturan kustom</option>}
        <optgroup label="Bawaan">{builtinCompressionPresets.map(preset => <option key={preset.id} value={preset.id}>{preset.name}</option>)}</optgroup>
        {presets.length > 0 && <optgroup label="Preset saya">{presets.map(preset => <option key={preset.id} value={preset.id}>{preset.name}</option>)}</optgroup>}
      </select></label>
      {presetError && <p className="text-muted-foreground" role="status">Preset tersimpan belum bisa dimuat. Preset bawaan tersedia.</p>}
      <CompressionPresetDialog options={compression} disabled={disabled} customPreset={presets.find(preset => preset.id === selection)}
        description="Sesuaikan pengaturan node ini, atau simpan sebagai preset."
        onApply={options => change({ compression: options })}
        onSave={preset => {
          setPresets(current => [preset, ...current])
          setPreferredPresetID(preset.id)
          change({ compression: preset.options })
        }}
        onRemove={id => setPresets(current => current.filter(preset => preset.id !== id))} />
    </>}
    {(node.kind === 'kiyo' || node.kind === 'compress') && <fieldset className="workflow-execution-fields" disabled={disabled}>
      <legend>Eksekusi</legend>
      <label>Durasi proses<select value={settings.sampleStart === undefined ? 'full' : 'sample'}
        onChange={event => change({ sampleStart: event.target.value === 'sample' ? 0 : undefined })}>
        <option value="full">Video penuh</option><option value="sample">Sample 1 menit</option>
      </select></label>
      {settings.sampleStart !== undefined && <>
        <label>Sample mulai · detik<Input type="number" min={0} step="any" value={settings.sampleStart}
          onChange={event => change({ sampleStart: Number(event.target.value) })} /></label>
        <p className="compress-hint">Node berikutnya akan memakai hasil sample ini.</p>
      </>}
      <label>Jika nama output sudah ada<select value={settings.outputPolicy ?? 'new'} onChange={event => {
        const policy = event.target.value
        change({ outputPolicy: policy === 'overwrite' || policy === 'ask' ? policy : 'new' })
      }}>
        <option value="new">Buat file baru</option><option value="overwrite">Timpa hasil lama</option><option value="ask">Hentikan pipeline</option>
      </select></label>
    </fieldset>}
    {node.kind === 'subtitle' && <>
      <label>Bahasa sumber<select value={settings.language} disabled={disabled} onChange={event => {
        const language = event.target.value
        change({ language, mode: language !== 'ja' && settings.mode === 'id' ? 'original' : settings.mode })
      }}>
        <option value="auto">Deteksi otomatis</option><option value="ja">Jepang</option><option value="en">English</option><option value="id">Indonesia</option>
      </select></label>
      <label>Output SRT<select value={settings.mode} disabled={disabled} onChange={event => change({ mode: event.target.value })}>
        <option value="original">Bahasa asli</option><option value="en">English</option>
        <option value="id" disabled={settings.language !== 'ja'}>Indonesia · sumber Jepang</option>
      </select></label>
    </>}
    {node.kind === 'mux' && <>
      <label className="workflow-check"><input type="checkbox" checked={settings.overwriteCompress ?? true}
        disabled={disabled} onChange={event => change({ overwriteCompress: event.target.checked })} /> Timpa hasil Compress</label>
      <p className="text-muted-foreground">Trek subtitle dari Pipeline diperbarui, dan trek bawaan tetap disimpan. Video dari node lain disimpan sebagai salinan.</p>
    </>}
    {node.kind === 'sink' && <p className="text-muted-foreground">Node lama. Hasil sudah tersedia di lokasi file dari tahap sebelumnya.</p>}
  </div>
}

export function WorkflowNodeOutput({ kind, source, previousVideo, step, queued, onResume, busy }: {
  kind: WorkflowKind
  source?: string
  previousVideo?: string
  step?: WorkflowStep
  queued: boolean
  onResume?: () => void
  busy?: boolean
}) {
  const input = kind === 'input'
  const files = input ? [source] : kind === 'kiyo' || kind === 'compress' || kind === 'mux' ? [step?.video] :
    [step?.subtitle, step?.englishSubtitle, ...(step?.outputs ?? [])]
  const paths = [...new Set(files.filter((path): path is string => !!path))]
  const engine = kind === 'input' || kind === 'sink' || kind === 'mux' ? undefined : kind
  const stopped = step?.status === 'failed' || step?.status === 'blocked'
  return <section className="workflow-output" aria-label={input ? 'Video sumber' : 'Hasil node'}>
    <div className="workflow-output-heading">
      <h3>{input ? 'Video sumber' : 'File output'}</h3>
      {!input && paths.length > 0 && <span>{paths.length} file</span>}
    </div>
    {(step || queued) && <div className="workflow-output-state">
      <WorkflowNodeStatus step={step} queued={queued} />
      {!input && <WorkflowNodeTiming step={step} />}
      {step?.error && <p role="status" className="text-destructive">{step.error}</p>}
      {(onResume || (stopped && (step.error || (engine && step.jobId)))) && <div className="workflow-output-log">
        {onResume && <Button size="sm" disabled={busy} onClick={onResume}>
          <HugeiconsIcon icon={PlayIcon} aria-hidden="true" />{busy ? 'Memulai…' : 'Lanjutkan dari sini'}
        </Button>}
        {stopped && (step.error || (engine && step.jobId)) &&
        <Dialog.Root>
          <Dialog.Trigger asChild><Button variant="outline" size="sm">
            <HugeiconsIcon icon={File01Icon} aria-hidden="true" />Lihat log
          </Button></Dialog.Trigger>
          <Dialog.Portal>
            <Dialog.Overlay className="file-dialog-overlay" />
            <Dialog.Content className="file-dialog workflow-log-dialog" aria-describedby={undefined}>
              <Dialog.Title>Log node</Dialog.Title>
              <JobLog key={step.jobId} engine={engine} id={step.jobId} fallback={step.error} />
              <div className="file-dialog-actions"><Dialog.Close asChild><Button variant="outline">Tutup</Button></Dialog.Close></div>
            </Dialog.Content>
          </Dialog.Portal>
        </Dialog.Root>}
      </div>}
    </div>}
    {!paths.length && <p className="workflow-output-empty">{input ? 'Pilih sumber video di tab Settings.' :
      step || queued ? 'Belum ada file output dari run ini.' : 'File output akan muncul setelah node dijalankan.'}</p>}
    {paths.map(path => <WorkflowOutputFile key={path} path={path}
      compareWith={step?.status === 'done' && (kind === 'kiyo' || kind === 'compress') ? previousVideo : undefined} />)}
  </section>
}

function WorkflowOutputFile({ path, compareWith }: { path: string; compareWith?: string }) {
  const [comparing, setComparing] = useState(false)
  const compareButton = useRef<HTMLButtonElement>(null)
  const name = path.split('/').at(-1)
  const video = !!videoType(path)
  const subtitle = /\.(srt|vtt)$/i.test(path)
  return <article className="workflow-output-file">
    <div className="workflow-output-file-label">
      <span>{video ? 'Video' : subtitle ? 'Subtitle' : 'File'}</span>
      <h4>{name}</h4>
    </div>
    {video && <MediaMetadata path={path} />}
    <div className="workflow-output-actions">
      {(video || subtitle) && <Dialog.Root>
        <Dialog.Trigger asChild><Button variant="outline" size="sm">
          <HugeiconsIcon icon={ViewIcon} aria-hidden="true" />Preview
        </Button></Dialog.Trigger>
        <Dialog.Portal>
          <Dialog.Overlay className="file-dialog-overlay" />
          <Dialog.Content className={`file-dialog ${video ? 'video-dialog' : 'subtitle-dialog'}`} aria-describedby={undefined}>
            <Dialog.Title>{name}</Dialog.Title>
            {video ? <Suspense fallback={<VideoLoading />}><VideoPreview path={path} /></Suspense> :
              <SubtitleViewer path={path} />}
            <div className="file-dialog-actions"><Dialog.Close asChild><Button variant="outline">Tutup</Button></Dialog.Close></div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>}
      {video && compareWith && compareWith !== path && videoType(compareWith) && <>
        <Button ref={compareButton} variant="outline" size="sm" onClick={() => setComparing(true)}>
          <HugeiconsIcon icon={LayoutTwoColumnIcon} aria-hidden="true" />Bandingkan
        </Button>
        {comparing && <Suspense fallback={<ComparisonLoading />}>
          <VideoComparison input={compareWith} output={path} onClose={() => setComparing(false)}
            onCloseAutoFocus={event => { event.preventDefault(); compareButton.current?.focus() }} />
        </Suspense>}
      </>}
      <Button asChild variant="ghost" size="sm"><a href={`/api/files/download?${new URLSearchParams({ path })}`}>
        <HugeiconsIcon icon={Download04Icon} aria-hidden="true" />Unduh
      </a></Button>
    </div>
  </article>
}
