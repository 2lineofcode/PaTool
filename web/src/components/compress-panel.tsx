import { ComparisonLoading, VideoLoading } from '@/components/media-loading'
import { useStoredPreference } from '@/lib/use-stored-preference'
import { useOutputConflict } from '@/components/use-output-conflict'
import { JobCardActions } from '@/components/job-card-actions'
import { Layers01Icon } from '@hugeicons/core-free-icons'
import { HugeiconsIcon } from '@hugeicons/react'
import { JobCardHeading } from '@/components/job-card-heading'
import { JobEmptyState } from '@/components/job-empty-state'
import { JobQueueHeading, useHideCompleted } from '@/components/job-queue-heading'
import { lazy, Suspense, useEffect, useState } from 'react'
import { Dialog } from 'radix-ui'
import { MediaPicker } from '@/components/media-picker'
import { ConfirmAction } from '@/components/confirm-action'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { isCompressVideo, compressStatus, builtinCompressionPresets, compressionBytesPerHour, sampleFullSize } from '@/lib/compression'
import type { CompressionOptions, CompressionPreset } from '@/lib/compression'
import { downloadBytes } from '@/lib/downloads'
import { mediaBitrate } from '@/lib/media-metadata'

const VideoComparison = lazy(() => import('@/components/video-comparison').then(module => ({ default: module.VideoComparison })))
const VideoPreview = lazy(() => import('@/components/video-preview').then(module => ({ default: module.VideoPreview })))
import { JobTiming } from '@/components/job-timing'
import type { JobTimes } from '@/components/job-timing'

type Job = JobTimes & { sample?: { start: number; duration: number; sourceDuration: number }; id: string; input: string; output: string; status: string; progress: number; error?: string; hasLog?: boolean; inputSize?: number; outputSize?: number; options?: CompressionOptions }
const initialVideo = () => new URLSearchParams(location.search).get('video') ?? ''
async function responseJSON<T>(response: Response): Promise<T> {
  if (!response.ok) throw new Error((await response.text()).trim() || `Permintaan gagal (${response.status}).`)
  return response.json()
}
const defaultPreset = builtinCompressionPresets.find(preset => preset.id === 'small1080')!
const defaultSelection = { presetID: defaultPreset.id, options: defaultPreset.options }

function parseSelection(value: unknown) {
  const saved = value as Partial<typeof defaultSelection> | null
  if (typeof saved?.presetID !== 'string' || !saved.options) return defaultSelection
  for (const key of Object.keys(defaultPreset.options) as (keyof CompressionOptions)[]) {
    if (typeof saved.options[key] !== typeof defaultPreset.options[key]) return defaultSelection
  }
  if ((saved.options.engine !== undefined && typeof saved.options.engine !== 'string') ||
      (saved.options.container !== undefined && saved.options.container !== 'mp4' && saved.options.container !== 'mkv') ||
      (saved.options.targetSizeMB !== undefined && typeof saved.options.targetSizeMB !== 'number')) return defaultSelection
  return { presetID: saved.presetID, options: saved.options }
}

export function CompressPanel() {
  const outputConflict = useOutputConflict()
  const [sampleStart, setSampleStart] = useStoredPreference('patool-compress-sample-start', 0)
  const [comparison, setComparison] = useState<Job | null>(null)
  const [preview, setPreview] = useState<string | null>(null)
  const [video, setVideo] = useState(initialVideo)
  const [{ presetID, options }, setSelection] = useStoredPreference('patool-compress-preset', defaultSelection, parseSelection)
  const [presets, setPresets] = useState<CompressionPreset[]>([])
  const [presetError, setPresetError] = useState('')
  const [settingsOpen, setSettingsOpen] = useState(false)
  const [draft, setDraft] = useState(options)
  const [presetName, setPresetName] = useState('')
  const [jobs, setJobs] = useState<Job[]>([])
  const [hideCompleted, setHideCompleted] = useHideCompleted('compress')
  const [deletedJobFiles, setDeletedJobFiles] = useState<Set<string>>(() => new Set())
  const [jobsLoaded, setJobsLoaded] = useState(false)
  const [jobsError, setJobsError] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState('')
  useEffect(() => {
    const controller = new AbortController()
    fetch('/api/compress/presets', { signal: controller.signal, cache: 'no-store' }).then(responseJSON<CompressionPreset[]>).then(setPresets).catch(e => { if (!controller.signal.aborted) setPresetError(e.message) })
    return () => controller.abort()
  }, [])
  useEffect(() => {
    const controller = new AbortController()
    let timer: number
    async function poll() {
      try {
        const result = await responseJSON<Job[]>(await fetch('/api/compress', { signal: controller.signal, cache: 'no-store' }))
        if (!controller.signal.aborted) { setJobs(result); setJobsLoaded(true); setJobsError('') }
      } catch (e) { if (!controller.signal.aborted) setJobsError(e instanceof Error ? e.message : 'Antrean tidak tersedia.') }
      if (!controller.signal.aborted) timer = window.setTimeout(poll, 2000)
    }
    void poll()
    return () => { controller.abort(); clearTimeout(timer) }
  }, [])
  function change<K extends keyof CompressionOptions>(key: K, value: CompressionOptions[K]) { setDraft(current => ({ ...current, [key]: value })) }
  async function submit(start?: number, from?: Job) {
    setBusy('create'); setError(''); setNotice('')
    try {
      const job = await outputConflict.submit<Job>('/api/compress', { path: from?.input ?? video, ...(from?.options ?? options), sampleStart: start })
      if (!job) return
      setJobs(current => [job, ...current.filter(item => item.id !== job.id)])
    } catch (e) { setError(e instanceof Error ? e.message : 'Compress gagal dimulai.') }
    finally { setBusy('') }
  }
  async function taskAction(id: string, action: 'cancel' | 'remove') {
    setBusy(action); setError(''); setNotice('')
    try {
      await responseJSON(await fetch(`/api/compress/${id}/${action}`, { method: 'POST' }))
      if (action === 'remove') {
        setJobs(current => current.filter(job => job.id !== id))
        setNotice('Riwayat dihapus. File hasil tetap disimpan.')
      }
      else setJobs(await responseJSON<Job[]>(await fetch('/api/compress', { cache: 'no-store' })))
    } catch (e) { setError(e instanceof Error ? e.message : 'Operasi gagal.'); throw e }
    finally { setBusy('') }
  }
  async function savePreset() {
    setBusy('preset'); setPresetError('')
    try {
      const preset = await responseJSON<CompressionPreset>(await fetch('/api/compress/presets', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: presetName, options: draft }) }))
      setPresets(current => [preset, ...current]); setSelection({ presetID: preset.id, options: { ...draft } }); setSettingsOpen(false); setPresetName('')
    } catch (e) { setPresetError(e instanceof Error ? e.message : 'Preset gagal disimpan.') }
    finally { setBusy('') }
  }
  async function removePreset() {
    setBusy('preset'); setPresetError('')
    try {
      await responseJSON(await fetch(`/api/compress/presets/${presetID}/remove`, { method: 'POST' }))
      setPresets(current => current.filter(preset => preset.id !== presetID)); setSelection({ presetID: 'custom', options })
    } catch (e) { setPresetError(e instanceof Error ? e.message : 'Preset gagal dihapus.') }
    finally { setBusy('') }
  }

  const availablePresets = [...builtinCompressionPresets, ...presets]
  const selectedPreset = availablePresets.find(preset => preset.id === presetID)
  const presetSummary = [
    options.engine === 'cpu' ? 'CPU' : 'GPU',
    options.codec === 'hevc' ? 'H.265' : options.codec.toUpperCase(),
    (options.container ?? 'mp4').toUpperCase(),
    ...(options.targetSizeMB ? [`Target ${options.targetSizeMB} MB`, 'Bitrate otomatis']
      : options.mode === 'bitrate' ? [mediaBitrate(options.videoBitrate * 1000)]
        : [`${options.engine === 'cpu' ? 'CRF' : 'CQ'} ${options.quality}`]),
    options.resolution === 'original' ? 'Resolusi asli' : `≤${options.resolution}p`,
  ]

  const filteredJobs = hideCompleted ? jobs.filter(job => job.status !== 'DONE_SUCCESSFUL') : jobs
  const visibleJobs = [...filteredJobs.filter(job => !job.status.startsWith('DONE_')).reverse(), ...filteredJobs.filter(job => job.status.startsWith('DONE_'))]

  return <section className="compress-panel" aria-label="Video compress">
    <form className="compress-form" onSubmit={event => { event.preventDefault(); void submit() }}>
      <div className="compress-heading"><h2>Video compress</h2></div>
      <label htmlFor="compress-video">Video</label><MediaPicker id="compress-video" value={video} disabled={!!busy} label="Pilih video" accepts={isCompressVideo} onChoose={(path) => { setVideo(path) }} />
      <label htmlFor="compress-preset">Preset</label><select id="compress-preset" value={selectedPreset?.id ?? 'custom'} disabled={!!busy} onChange={event => { const preset = availablePresets.find(p => p.id === event.target.value); setSelection({ presetID: event.target.value, options: preset?.options ?? options }) }}><option value="custom">Custom</option><optgroup label="Bawaan">{builtinCompressionPresets.map(preset => <option key={preset.id} value={preset.id}>{preset.name}</option>)}</optgroup>{presets.length > 0 && <optgroup label="Preset saya">{presets.map(preset => <option key={preset.id} value={preset.id}>{preset.name}</option>)}</optgroup>}</select>
      <Button type="button" variant="outline" size="sm" disabled={!!busy} onClick={() => { setDraft({ ...options }); setPresetName(''); setSettingsOpen(true) }}>Atur preset</Button>
      {presetError && !settingsOpen && <p role="alert" className="destructive">{presetError}</p>}
      <div className="job-detail" role="group" aria-label="Ringkasan preset">
        {presetSummary.map((label, index) => <Badge key={`${index}/${label}`} variant="secondary">
          {index === 0 && <HugeiconsIcon icon={Layers01Icon} size={12} aria-hidden="true" />}
          {label}
        </Badge>)}
      </div>
      <div className="compress-sample-controls"><label htmlFor="compress-sample-start">Sample mulai · detik</label><div className="compress-preset-actions"><Input id="compress-sample-start" type="number" min={0} step={1} required value={sampleStart} disabled={!!busy} onChange={event => setSampleStart(Number(event.target.value))} /><Button type="button" variant="outline" disabled={!video || !!busy || !Number.isFinite(sampleStart) || sampleStart < 0} onClick={() => void submit(sampleStart)}>Antrekan sample 1 menit</Button></div></div>
      <Button type="submit" disabled={!video || !!busy}>{busy === 'create' ? 'Mengirim…' : 'Antrekan compress'}</Button>
      {error && <p role="alert" className="destructive">{error}</p>}{notice && <p role="status" className="compress-hint">{notice}</p>}
    </form>
    <div className="compress-queue"><JobQueueHeading count={visibleJobs.length} hideCompleted={hideCompleted} onHideCompletedChange={setHideCompleted} />
      {jobsError && <p role="alert" className="destructive">{jobsError}</p>}
      <div className="compress-jobs" aria-label="Antrean compress">{visibleJobs.map(job => {
        const done = job.status.startsWith('DONE_'), success = job.status === 'DONE_SUCCESSFUL'
        const mkv = /\.mkv$/i.test(job.output)
        const progress = success ? 100 : Math.max(0, Math.min(100, job.progress || 0))
        const saved = job.inputSize && job.outputSize !== undefined ? (1 - job.outputSize / job.inputSize) * 100 : undefined
        const sizeSummary = !job.sample && job.inputSize !== undefined && <span className={saved !== undefined && saved < 0 ? 'text-destructive' : 'text-muted-foreground'}>
          {downloadBytes(job.inputSize)}{job.outputSize !== undefined ? ` → ${downloadBytes(job.outputSize)}` : ''}
          {saved !== undefined ? saved >= 0 ? ` · Hemat ${saved.toFixed(1)}%` : ` · Lebih besar ${(-saved).toFixed(1)}%` : ''}
        </span>
        const settings = job.options
        const detail = settings && [
          settings.engine === 'cpu' ? 'CPU' : 'GPU',
          settings.codec.toUpperCase(),
          ...(settings.targetSizeMB
            ? [`Target ${settings.targetSizeMB} MB`, `${settings.videoBitrate} kbps`]
            : [settings.mode === 'bitrate' ? `${settings.videoBitrate} kbps` : `${settings.engine === 'cpu' ? 'CRF' : 'CQ'} ${settings.quality}`]),
          settings.resolution === 'original' ? 'Resolusi asli' : `≤${settings.resolution}p`,
        ]
        return <article className="compress-job" key={job.id} data-job-id={job.id} data-state={job.status}>
          <JobCardHeading input={job.input} detail={detail} icon={Layers01Icon} status={job.status} statusLabel={compressStatus[job.status] ?? job.status} />
          <JobTiming job={job} sizeSummary={sizeSummary} />
          {!done && job.status !== 'QUEUED' && <div className="compress-progress"><progress max={100} value={progress} aria-label={`Progres ${job.input}`} /><span>{progress.toFixed(0)}%</span></div>}
          {job.sample && <p className="compress-hint">Sample dari {job.sample.start} dtk · {job.sample.duration.toFixed(1)} dtk{job.outputSize !== undefined && <> · {downloadBytes(job.outputSize)} · Estimasi penuh ≈ {downloadBytes(sampleFullSize(job.outputSize, job.sample.duration, job.sample.sourceDuration))}</>}</p>}
          {!job.sample && job.options?.targetSizeMB && job.outputSize !== undefined && job.outputSize > job.options.targetSizeMB * 1e6 ? <p className="destructive compress-hint">Hasil melewati target {job.options.targetSizeMB} MB. Turunkan target lalu coba lagi.</p> : null}
          <p className="compress-output" title={job.output}>{deletedJobFiles.has(job.id) ? 'File hasil sudah dihapus.' : job.output}</p>{job.error && <details><summary>Detail error</summary><pre>{job.error}</pre></details>}
            <div className="compress-job-actions">
            {job.status === 'DONE_ERROR' && <Button type="button" variant="outline" size="sm" disabled={!!busy || !job.options} title={job.options ? undefined : 'Pengaturan compress job ini tidak tersimpan.'} onClick={() => void submit(job.sample?.start, job)}>Coba lagi</Button>}
            {!done && <ConfirmAction title="Batalkan compress?" description={`Proses compress ${job.input} akan dihentikan. File sumber tetap disimpan.`} confirmLabel="Cancel" onConfirm={() => taskAction(job.id, 'cancel')}><Button variant="outline" size="sm" disabled={!!busy}>Cancel</Button></ConfirmAction>}
            {success && !deletedJobFiles.has(job.id) && <>
              {!mkv && <>
                <Button variant="outline" size="sm" onClick={() => setPreview(job.output)}>Lihat hasil</Button>
                <Button variant="outline" size="sm" onClick={() => setComparison(job)}>Bandingkan</Button>
              </>}
              {job.sample && job.options && <Button size="sm" disabled={!!busy} onClick={() => void submit(undefined, job)}>Antrekan video penuh</Button>}
              <Button variant="outline" size="sm" asChild><a href={`/api/files/download?${new URLSearchParams({ path: job.output })}`}>Download</a></Button>
            </>}
          <JobCardActions engine="compress" id={job.id} output={job.output} hasLog={!!job.hasLog} canRemove={done} busy={!!busy} fileDeleted={deletedJobFiles.has(job.id)} onRemove={() => taskAction(job.id, 'remove')} onFileDeleted={() => setDeletedJobFiles(current => new Set([...current, job.id]))} />
          </div>
        </article>
      })}{!visibleJobs.length && jobs.length > 0 && !jobsError && <p className="compress-hint" role="status">Semua job selesai disembunyikan.</p>}{!jobs.length && !jobsError && <JobEmptyState loading={!jobsLoaded} icon={Layers01Icon} title="Belum ada video yang diproses" description="Pilih video dan preset di sebelah kiri. Coba sample 1 menit untuk membandingkan kualitas sebelum compress penuh." pickerId="compress-video" label="Pilih video" disabled={!!busy} />}</div>
    </div>
    {comparison && <Suspense fallback={<ComparisonLoading />}><VideoComparison input={comparison.input} output={comparison.output} start={comparison.sample?.start ?? 0} duration={comparison.sample?.duration} onClose={() => setComparison(null)} details={<>{comparison.sample ? 'Sample' : 'Video penuh'}{comparison.outputSize !== undefined ? ` · Hasil ${downloadBytes(comparison.outputSize)}` : ''}{comparison.sample && comparison.outputSize !== undefined ? ` · Estimasi penuh ≈ ${downloadBytes(sampleFullSize(comparison.outputSize, comparison.sample.duration, comparison.sample.sourceDuration))}` : ''}{comparison.options ? ` · ${comparison.options.engine === 'cpu' ? 'CPU' : 'GPU'} ${comparison.options.codec.toUpperCase()} · ${comparison.options.mode === 'bitrate' ? comparison.options.videoBitrate + ' kbps' : (comparison.options.engine === 'cpu' ? 'CRF ' : 'CQ ') + comparison.options.quality}` : ''}</>} /></Suspense>}
    <Dialog.Root open={!!preview} onOpenChange={open => { if (!open) setPreview(null) }}><Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className="file-dialog video-dialog"><Dialog.Title>Hasil compress</Dialog.Title><Dialog.Description className="sr-only">Preview hasil video compress.</Dialog.Description>{preview && <Suspense fallback={<VideoLoading />}><VideoPreview key={preview} path={preview} /></Suspense>}<div className="file-dialog-actions"><Dialog.Close asChild><Button variant="outline">Tutup</Button></Dialog.Close></div></Dialog.Content></Dialog.Portal></Dialog.Root>
    <Dialog.Root open={settingsOpen} onOpenChange={open => { if (!busy) setSettingsOpen(open) }}><Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className="file-dialog compress-settings-dialog">
      <Dialog.Title>Atur preset</Dialog.Title><Dialog.Description>Sesuaikan untuk video ini, atau simpan sebagai preset.</Dialog.Description>
      <form className="compress-dialog-form" onSubmit={event => {
        event.preventDefault()
        if ((event.nativeEvent as SubmitEvent).submitter?.getAttribute('value') === 'save') { void savePreset(); return }
        if (JSON.stringify(draft) !== JSON.stringify(options)) { setSelection({ presetID: 'custom', options: { ...draft } }) }
        setSettingsOpen(false)
      }}>
      <label htmlFor="compress-engine">Engine<select id="compress-engine" value={draft.engine ?? 'gpu'} disabled={!!busy} onChange={event => setDraft(current => ({ ...current, engine: event.target.value, codec: event.target.value === 'cpu' ? 'hevc' : current.codec }))}><option value="gpu">GPU · NVIDIA NVENC</option><option value="cpu">CPU · x265 Medium</option></select></label>
      <div className="compress-options-grid">
        <label htmlFor="compress-codec">Codec<select id="compress-codec" value={draft.codec} disabled={!!busy} onChange={event => change('codec', event.target.value)}><option value="h264" disabled={draft.engine === 'cpu'}>H.264</option><option value="hevc">H.265</option><option value="av1" disabled={draft.engine === 'cpu'}>AV1</option></select></label>
        <label htmlFor="compress-container">Container<select id="compress-container" value={draft.container ?? 'mp4'} disabled={!!busy} onChange={event => change('container', event.target.value === 'mkv' ? 'mkv' : 'mp4')}><option value="mp4">MP4</option><option value="mkv">MKV</option></select></label>
      </div>
      <div className="compress-options-grid">
        <label htmlFor="compress-mode">Mode<select id="compress-mode" value={draft.targetSizeMB !== undefined ? 'target' : draft.mode} disabled={!!busy} onChange={event => { const mode = event.target.value; setDraft(current => ({ ...current, mode: mode === 'target' ? 'bitrate' : mode, targetSizeMB: mode === 'target' ? 500 : undefined, audioBitrate: mode === 'target' && current.audioBitrate === -2 ? 128 : current.audioBitrate })) }}><option value="target">Target ukuran</option><option value="bitrate">Bitrate</option><option value="quality">Kualitas {draft.engine === 'cpu' ? 'CRF' : 'CQ'}</option></select></label>
        {draft.targetSizeMB !== undefined ? <label htmlFor="compress-target-size">Target video penuh · MB<Input id="compress-target-size" type="number" min={1} max={100000} step={1} required value={draft.targetSizeMB} disabled={!!busy} onChange={event => change('targetSizeMB', Number(event.target.value) || 0)} /></label> : draft.mode === 'quality' ? <label htmlFor="compress-quality">{draft.engine === 'cpu' ? 'CRF' : 'CQ'} · 18–40<Input id="compress-quality" type="number" min={18} max={40} required value={draft.quality} disabled={!!busy} onChange={event => change('quality', Number(event.target.value))} /></label> : <label htmlFor="compress-bitrate">Bitrate video · kbps<Input id="compress-bitrate" type="number" min={200} max={50000} step={1} required value={draft.videoBitrate} disabled={!!busy} onChange={event => change('videoBitrate', Number(event.target.value))} /></label>}
      </div>
      <div className="compress-options-grid">
        <label htmlFor="compress-resolution">Resolusi maks.<select id="compress-resolution" value={draft.resolution} disabled={!!busy} onChange={event => change('resolution', event.target.value)}><option value="original">Asli</option><option value="1080">1920 × 1080</option><option value="720">1280 × 720</option><option value="480">854 × 480</option></select></label>
        <label htmlFor="compress-fps">FPS maks.<select id="compress-fps" value={draft.fps} disabled={!!busy} onChange={event => change('fps', Number(event.target.value))}><option value={0}>Asli</option><option value={24}>24</option><option value={30}>30</option><option value={60}>60</option></select></label>
      </div>
      <label htmlFor="compress-audio">Audio · trek pertama</label><select id="compress-audio" value={draft.audioBitrate} disabled={!!busy} onChange={event => change('audioBitrate', Number(event.target.value))}>{[64, 96, 128, 160, 192].map(rate => <option key={rate} value={rate}>{rate} kbps</option>)}<option value={-2} disabled={draft.targetSizeMB !== undefined}>Asli · copy</option><option value={-1}>Tanpa audio</option></select>
        <p className="compress-hint">{draft.targetSizeMB !== undefined ? 'Bitrate otomatis dari durasi penuh, audio AAC/tanpa audio dan margin 5%. Target bukan batas byte pasti; sample memakai bitrate yang sama.' : draft.mode === 'bitrate' ? `≈ ${downloadBytes(compressionBytesPerHour(draft))}/jam. Ukuran akhir bisa berbeda.${draft.audioBitrate === -2 ? ' Audio copy belum termasuk estimasi.' : ''}` : `${draft.engine === 'cpu' ? 'CRF' : 'CQ'} lebih besar = file lebih kecil, detail berkurang.`}</p>
        <div className="compress-save-preset"><label htmlFor="compress-preset-name">Nama preset baru (opsional)</label><div className="compress-preset-actions"><Input id="compress-preset-name" maxLength={100} value={presetName} disabled={!!busy} placeholder="Mis. Video hemat" onChange={event => setPresetName(event.target.value)} /><Button type="submit" value="save" variant="outline" disabled={!!busy || !presetName.trim()}>Simpan preset</Button></div></div>
        {presetError && <p role="alert" className="destructive">{presetError}</p>}
        <div className="file-dialog-actions">{presets.some(p => p.id === presetID) && <ConfirmAction title="Hapus preset?" description={`Preset ${presets.find(preset => preset.id === presetID)?.name ?? ""} akan dihapus dari server. Job dan file tetap disimpan.`} confirmLabel="Hapus preset" onConfirm={removePreset}><Button type="button" variant="ghost" disabled={!!busy}>Hapus preset</Button></ConfirmAction>}<Button type="button" variant="outline" disabled={!!busy} onClick={() => setSettingsOpen(false)}>Batal</Button><Button type="submit" disabled={!!busy}>Terapkan</Button></div>
      </form>
    </Dialog.Content></Dialog.Portal></Dialog.Root>
    {outputConflict.dialog}
  </section>
}
