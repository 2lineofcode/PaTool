import { useStoredPreference } from '@/lib/use-stored-preference'
import { useOutputConflict } from '@/components/use-output-conflict'
import { JobCardActions } from '@/components/job-card-actions'
import { UserCircleIcon, Video01Icon } from '@hugeicons/core-free-icons'
import { JobCardHeading } from '@/components/job-card-heading'
import { JobEmptyState } from '@/components/job-empty-state'
import { JobQueueHeading, useHideCompleted } from '@/components/job-queue-heading'
import { lazy, Suspense, useEffect, useState } from 'react'
import { Dialog } from 'radix-ui'
import { MediaPicker } from '@/components/media-picker'
import { ConfirmAction } from '@/components/confirm-action'
import { Input } from '@/components/ui/input'
import { Button } from '@/components/ui/button'
import { parseKiyoProgress } from '@/lib/kiyo-progress'
import { isCompressVideo } from '@/lib/compression'
import { isRestorePhoto } from '@/lib/file-selection'

const VideoComparison = lazy(() => import('@/components/video-comparison').then(module => ({ default: module.VideoComparison })))
const VideoPreview = lazy(() => import('@/components/video-preview').then(module => ({ default: module.VideoPreview })))
import { JobTiming } from '@/components/job-timing'
import type { JobTimes } from '@/components/job-timing'

type Job = JobTimes & { sample?: { start: number; duration: number }; id: string; input: string; model: string; modelLabel?: string; sensitivity: string; max1080: boolean; skipCheck?: boolean; fidelity?: number; status: string; output: string; error: string; log: string }
const photoURL = (path: string) => `/api/files/stream?${new URLSearchParams({ path })}`
const formatFidelity = (value: number) => value.toLocaleString('id-ID', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
const initialVideo = () => new URLSearchParams(location.search).get('video') ?? ''
const status: Record<string, string> = { queued: 'Persiapan', running: 'Memproses', cancelling: 'Membatalkan…', cancelled: 'Dibatalkan', error: 'Gagal', done: 'Selesai', skipped: 'Dilewati' }
const active = (job: Job) => ['queued', 'running', 'cancelling'].includes(job.status)
async function responseJSON<T>(response: Response): Promise<T> {
  if (!response.ok) throw new Error((await response.text()).trim() || `Permintaan gagal (${response.status}).`)
  return response.json()
}
export function KiyoPanel({ restore = false, workerOnline, queueEnabled = restore }: { restore?: boolean; workerOnline?: boolean; queueEnabled?: boolean }) {
  const title = restore ? 'Restorasi wajah' : 'Kiyo / LTX'
  const api = restore ? '/api/restore' : '/api/kiyo'
  const outputConflict = useOutputConflict()
  const [video, setVideo] = useState(initialVideo)
  const [photo, setPhoto] = useState(() => new URLSearchParams(location.search).get('photo') ?? '')
  const [fidelity, setFidelity] = useStoredPreference('patool-codeformer-fidelity', 0.5)
  const [sampleStart, setSampleStart] = useStoredPreference('patool-kiyo-sample-start', 0)
  const [model, setModel] = useStoredPreference('patool-kiyo-model', 'kiyo-ltx-v1')
  const [sensitivity, setSensitivity] = useStoredPreference('patool-kiyo-sensitivity', 'high')
  const [max1080, setMax1080] = useStoredPreference('patool-kiyo-max1080', true)
  const [skipCheck, setSkipCheck] = useStoredPreference('patool-kiyo-skip-check', true)
  const [jobs, setJobs] = useState<Job[]>([])
  const [hideCompleted, setHideCompleted] = useHideCompleted(restore ? 'keep' : 'kiyo')
  const [deletedJobFiles, setDeletedJobFiles] = useState<Set<string>>(() => new Set())
  const [jobsLoaded, setJobsLoaded] = useState(false)
  const [jobsError, setJobsError] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [comparison, setComparison] = useState<Job | null>(null)
  const [preview, setPreview] = useState<string | null>(null)
  useEffect(() => {
    const controller = new AbortController()
    let timer: number
    async function poll() {
      try {
        const result = await responseJSON<Job[]>(await fetch(api, { signal: controller.signal, cache: 'no-store' }))
        if (!controller.signal.aborted) { setJobs(result); setJobsLoaded(true); setJobsError('') }
      } catch (e) { if (!controller.signal.aborted) setJobsError(e instanceof Error ? e.message : 'Worker tidak tersedia.') }
      if (!controller.signal.aborted) timer = window.setTimeout(poll, 2000)
    }
    void poll()
    return () => { controller.abort(); clearTimeout(timer) }
  }, [api])
  async function submit(start?: number, from?: Job) {
    setBusy(true); setError('')
    try {
      const settings = restore
        ? { model: 'codeformer', fidelity: from?.fidelity ?? fidelity }
        : { model: from?.model ?? model, sensitivity: from?.sensitivity ?? sensitivity, skipCheck: from ? from.skipCheck ?? false : skipCheck, max1080: from?.max1080 ?? max1080 }
      const job = await outputConflict.submit<Job>(api, {
        path: from?.input ?? (restore ? photo : video), ...settings,
        sampleStart: start,
      })
      if (!job) return
      setJobs(current => [job, ...current.filter(item => item.id !== job.id)])
    } catch (e) { setError(e instanceof Error ? e.message : 'Restorasi gagal dimulai.') }
    finally { setBusy(false) }
  }
  async function taskAction(id: string, action: 'cancel' | 'remove') {
    setBusy(true); setError('')
    try {
      await responseJSON(await fetch(`${api}/${id}/${action}`, { method: 'POST' }))
      setJobs(await responseJSON<Job[]>(await fetch(api, { cache: 'no-store' })))
    } catch (e) { setError(e instanceof Error ? e.message : 'Operasi gagal.'); throw e }
    finally { setBusy(false) }
  }

  const filteredJobs = hideCompleted ? jobs.filter(job => job.status !== 'done') : jobs
  const visibleJobs = [...filteredJobs.filter(active).reverse(), ...filteredJobs.filter(job => !active(job))]
  const workerBusy = !queueEnabled && jobs.some(active)
  const disabled = !(restore ? photo : video) || !!jobsError || busy || workerBusy || workerOnline === false

  function summary(job: Job) {
    if (job.model === 'codeformer') return ['CodeFormer', `Fidelity ${formatFidelity(job.fidelity ?? 0.5)}`, 'PNG']
    if (job.model === 'keep') return [job.modelLabel ?? 'KEEP', 'Arsip']
    return [job.model, job.sensitivity, job.max1080 ? '≤1080p' : '', job.skipCheck ? 'Pemeriksaan awal dilewati' : ''].filter(Boolean)
  }

  return <section className="compress-panel" aria-label={title}>
    <form className="compress-form" onSubmit={event => { event.preventDefault(); void submit() }}>
      <div className="compress-heading"><h2>{title}</h2><span>{restore ? 'CodeFormer' : 'Kukkiri'}</span></div>
      <label htmlFor="kiyo-file">{restore ? 'Foto' : 'Video'}</label>
      <MediaPicker id="kiyo-file" value={restore ? photo : video} disabled={busy} label={restore ? 'Pilih foto' : 'Pilih video'} accepts={restore ? isRestorePhoto : isCompressVideo} onChoose={restore ? setPhoto : setVideo} />

      {restore ? <>
        <label htmlFor="codeformer-fidelity">Fidelity · {formatFidelity(fidelity)}</label>
        <input id="codeformer-fidelity" type="range" min={0} max={1} step={0.05} value={fidelity} disabled={busy} onChange={event => setFidelity(event.target.valueAsNumber)} />
        <p className="compress-hint">Nilai lebih tinggi lebih menjaga ciri wajah asli. Hasil disimpan sebagai PNG pada resolusi asli.</p>
      </> : <>
      <label htmlFor="kiyo-model">Model</label><select id="kiyo-model" value={model} disabled={busy} onChange={event => setModel(event.target.value)}><option value="kiyo-v4">Kiyo v4 · Cepat</option><option value="kiyo-ltx-v1">Kiyo LTX v1 · Detail</option></select>
      <label htmlFor="kiyo-sensitivity">Sensitivitas</label><select id="kiyo-sensitivity" value={sensitivity} disabled={busy} onChange={event => setSensitivity(event.target.value)}><option value="low">Low</option><option value="normal">Normal</option><option value="high">High</option></select>
      <label className="kiyo-limit"><input type="checkbox" checked={max1080} disabled={busy} onChange={event => setMax1080(event.target.checked)} /> Batasi output ke 1080p</label>
      <label className="kiyo-limit"><input type="checkbox" checked={skipCheck} disabled={busy} onChange={event => setSkipCheck(event.target.checked)} /> Lewati pemeriksaan awal</label>
      {model === 'kiyo-ltx-v1' && <p className="compress-hint">LTX lebih lambat pada GPU 12 GB. Persiapan pertama bisa lama.</p>}
      </>}
      {!restore && <div className="compress-sample-controls"><label htmlFor="kiyo-sample-start">Sample mulai · detik</label><div className="compress-preset-actions"><Input id="kiyo-sample-start" type="number" min={0} step={1} value={sampleStart} disabled={busy} onChange={event => setSampleStart(Number(event.target.value))} /><Button type="button" variant="outline" disabled={disabled || !Number.isFinite(sampleStart) || sampleStart < 0} onClick={() => void submit(sampleStart)}>{queueEnabled ? 'Antrekan sample 1 menit' : 'Sample 1 menit'}</Button></div></div>}
      <div className="grid">
        <Button type="submit" disabled={disabled}>{busy ? 'Mengirim…' : restore ? 'Antrekan foto' : queueEnabled ? 'Antrekan video' : workerBusy ? 'Sedang memproses…' : 'Jalankan'}</Button>
      </div>
      {workerOnline === false && <p className="compress-hint" role="status">Worker {restore ? 'Restore' : 'Kiyo'} sedang offline. Riwayat dan hasil lama tetap bisa dibuka.</p>}
      <p className="compress-hint">{restore ? 'Foto diproses berurutan saat slot GPU tersedia.' : 'Kiyo memproses satu video per giliran. Kiyo dan Restore berbagi slot GPU.'} File sumber tetap disimpan.</p>{error && <p role="alert" className="destructive">{error}</p>}
    </form>
    <div className="compress-queue"><JobQueueHeading count={visibleJobs.length} hideCompleted={hideCompleted} onHideCompletedChange={setHideCompleted} />{jobsError && <p role="alert" className="destructive">{jobsError}</p>}
      <div className="compress-jobs" aria-label={`Daftar job ${title}`}>{visibleJobs.map(job => {
        const progress = parseKiyoProgress(job.log ?? '')
        const percent = progress?.percent
        const waiting = job.status === 'queued' && queueEnabled
        return <article className="compress-job" data-kiyo-id={job.id} key={job.id} data-state={job.status}>
        <JobCardHeading input={job.input} detail={summary(job)} icon={restore ? UserCircleIcon : Video01Icon} status={job.status} statusLabel={waiting ? (restore ? 'Menunggu GPU' : 'Menunggu giliran') : status[job.status] ?? job.status} />
          <JobTiming job={job} />
        {job.sample && <p className="compress-hint">Sample maks. {job.sample.duration} dtk · Mulai {job.sample.start} dtk</p>}
        {active(job) && !waiting && <div className="kiyo-progress" data-progress-stage={progress?.stage}>
          <div className="compress-job-heading"><span>{restore ? 'Total' : 'Total (CLI)'} · {progress?.label ?? 'Menunggu laporan progres'}</span><span>{percent === undefined ? '—' : `${percent.toFixed(1)}%`}</span></div>
          <div className="compress-progress"><progress max={100} value={percent} aria-label={`Progres ${title} ${progress?.label ?? 'persiapan'}`} /></div>
          {progress && active(job) && (progress.etaMinutes !== undefined || progress.fps !== undefined) && <p className="compress-hint">{progress.etaMinutes !== undefined ? `${progress.etaInPass ? 'Sisa tahap' : 'Sisa proses'} ≈ ${progress.etaMinutes.toFixed(1)} menit` : ''}{progress.etaMinutes !== undefined && progress.fps !== undefined ? ' · ' : ''}{progress.fps !== undefined ? `${progress.fps} fps` : ''}</p>}
        </div>}
        {job.error && <p className={job.status === 'error' ? 'destructive' : 'compress-hint'}>{job.error}</p>}
        {active(job) && job.log && <details><summary>Log</summary><pre>{job.log}</pre></details>}
        {job.output && <p className="compress-output" title={job.output}>{deletedJobFiles.has(job.id) ? 'File hasil sudah dihapus.' : job.output}</p>}
        <div className="compress-job-actions">
          {job.status === 'error' && <Button type="button" variant="outline" size="sm" disabled={busy || workerBusy || !!jobsError || workerOnline === false || job.model === 'keep'} title={job.model === 'keep' ? 'Model KEEP arsip sudah tidak tersedia.' : undefined} onClick={() => void submit(job.sample?.start, job)}>Coba lagi</Button>}
          {active(job) && <ConfirmAction title={`Batalkan job ${title}?`} description={waiting ? `${job.input} akan dikeluarkan dari antrean.` : `Job ${job.input} akan dihentikan. Progres job ini tidak bisa dilanjutkan dari titik yang sama.`} confirmLabel="Cancel job" onConfirm={() => taskAction(job.id, 'cancel')}><Button variant="outline" size="sm" disabled={busy || job.status === 'cancelling'}>Cancel</Button></ConfirmAction>}
          {job.status === 'done' && !deletedJobFiles.has(job.id) && <>
            <Button variant="outline" size="sm" onClick={() => setPreview(job.output)}>Lihat hasil</Button>
            <Button variant="outline" size="sm" onClick={() => setComparison(job)}>Bandingkan</Button>
            {!restore && job.sample && <Button size="sm" disabled={busy || workerBusy || !!jobsError || workerOnline === false} onClick={() => void submit(undefined, job)}>{queueEnabled ? 'Antrekan video penuh' : 'Jalankan penuh'}</Button>}
            <Button variant="outline" size="sm" asChild><a href={`/api/files/download?${new URLSearchParams({ path: job.output })}`}>Download</a></Button>
          </>}
          <JobCardActions engine={restore ? 'keep' : 'kiyo'} id={job.id} output={job.output} hasLog={!active(job) && !!job.log} canRemove={!active(job)} busy={busy} fileDeleted={deletedJobFiles.has(job.id)} onRemove={() => taskAction(job.id, 'remove')} onFileDeleted={() => setDeletedJobFiles(current => new Set([...current, job.id]))} />
        </div>
      </article>
      })}{!visibleJobs.length && jobs.length > 0 && !jobsError && <p className="compress-hint" role="status">Semua job selesai disembunyikan.</p>}{!jobs.length && !jobsError && <JobEmptyState loading={!jobsLoaded} icon={restore ? UserCircleIcon : Video01Icon} title={`Belum ada proses ${title}`} description={restore ? 'Pilih foto JPG, PNG, atau WebP untuk memulai restorasi.' : 'Pilih video dan model di sebelah kiri, lalu jalankan. Progres dan hasil video akan muncul di sini.'} pickerId="kiyo-file" label={restore ? 'Pilih foto' : 'Pilih video'} disabled={busy} />}</div>
    </div>
    {comparison?.model === 'codeformer' ? <Dialog.Root open onOpenChange={open => { if (!open) setComparison(null) }}>
      <Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className="file-dialog video-dialog">
        <Dialog.Title>Bandingkan foto</Dialog.Title><Dialog.Description>{summary(comparison).join(' · ')}</Dialog.Description>
        <div className="grid grid-cols-2 gap-3">
          <figure><figcaption>Asli</figcaption><img className="file-image-preview" src={photoURL(comparison.input)} alt="Foto asli" /></figure>
          <figure><figcaption>Hasil</figcaption><img className="file-image-preview" src={photoURL(comparison.output)} alt="Foto hasil restorasi" /></figure>
        </div>
        <div className="file-dialog-actions"><Dialog.Close asChild><Button variant="outline">Tutup</Button></Dialog.Close></div>
      </Dialog.Content></Dialog.Portal>
    </Dialog.Root> : comparison && <Suspense fallback={<p role="status">Memuat pembanding…</p>}><VideoComparison input={comparison.input} output={comparison.output} start={comparison.sample?.start ?? 0} duration={comparison.sample?.duration} onClose={() => setComparison(null)} details={summary(comparison).join(' · ')} /></Suspense>}
    <Dialog.Root open={!!preview} onOpenChange={open => { if (!open) setPreview(null) }}><Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className="file-dialog video-dialog"><Dialog.Title>Hasil {title}</Dialog.Title><Dialog.Description className="sr-only">Pratinjau hasil restorasi.</Dialog.Description>{preview && (isRestorePhoto(preview) ? <img className="file-image-preview" src={photoURL(preview)} alt="Foto hasil restorasi" /> : <Suspense fallback={<p role="status">Memuat player…</p>}><VideoPreview key={preview} path={preview} /></Suspense>)}<div className="file-dialog-actions"><Dialog.Close asChild><Button variant="outline">Tutup</Button></Dialog.Close></div></Dialog.Content></Dialog.Portal></Dialog.Root>
    {outputConflict.dialog}
  </section>
}
