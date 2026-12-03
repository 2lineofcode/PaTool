import { useStoredPreference } from '@/lib/use-stored-preference'
import { useOutputConflict } from '@/components/use-output-conflict'
import { JobMoreMenu } from '@/components/job-more-menu'
import { Video01Icon } from '@hugeicons/core-free-icons'
import { Badge } from '@/components/ui/badge'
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

const VideoComparison = lazy(() => import('@/components/video-comparison').then(module => ({ default: module.VideoComparison })))
const VideoPreview = lazy(() => import('@/components/video-preview').then(module => ({ default: module.VideoPreview })))
import { JobTiming } from '@/components/job-timing'
import type { JobTimes } from '@/components/job-timing'

type Job = JobTimes & { sample?: { start: number; duration: number }; id: string; input: string; model: string; sensitivity: string; max1080: boolean; skipCheck?: boolean; status: string; output: string; error: string; log: string }
const parent = (path: string) => path.split('/').slice(0, -1).join('/')
const initialVideo = () => new URLSearchParams(location.search).get('video') ?? ''
const status: Record<string, string> = { queued: 'Persiapan', running: 'Memproses', cancelling: 'Membatalkan…', cancelled: 'Dibatalkan', error: 'Gagal', done: 'Selesai', skipped: 'Dilewati' }
const active = (job: Job) => ['queued', 'running', 'cancelling'].includes(job.status)
async function responseJSON<T>(response: Response): Promise<T> {
  if (!response.ok) throw new Error((await response.text()).trim() || `Permintaan gagal (${response.status}).`)
  return response.json()
}
export function KiyoPanel() {
  const outputConflict = useOutputConflict()
  const [video, setVideo] = useState(initialVideo)
  const [sampleStart, setSampleStart] = useStoredPreference('patool-kiyo-sample-start', 0)
  const [model, setModel] = useStoredPreference('patool-kiyo-model', 'kiyo-ltx-v1')
  const [sensitivity, setSensitivity] = useStoredPreference('patool-kiyo-sensitivity', 'high')
  const [max1080, setMax1080] = useStoredPreference('patool-kiyo-max1080', true)
  const [skipCheck, setSkipCheck] = useStoredPreference('patool-kiyo-skip-check', true)
  const [jobs, setJobs] = useState<Job[]>([])
  const [hideCompleted, setHideCompleted] = useHideCompleted('kiyo')
  const [deletedJobFiles, setDeletedJobFiles] = useState<Set<string>>(() => new Set())
  const [jobsLoaded, setJobsLoaded] = useState(false)
  const [jobsError, setJobsError] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [comparison, setComparison] = useState<Job | null>(null)
  const [preview, setPreview] = useState<string | null>(null)
  const running = jobs.some(active)
  useEffect(() => {
    const controller = new AbortController()
    let timer: number
    async function poll() {
      try {
        const result = await responseJSON<Job[]>(await fetch('/api/kiyo', { signal: controller.signal, cache: 'no-store' }))
        if (!controller.signal.aborted) { setJobs(result); setJobsLoaded(true); setJobsError('') }
      } catch (e) { if (!controller.signal.aborted) setJobsError(e instanceof Error ? e.message : 'Worker tidak tersedia.') }
      if (!controller.signal.aborted) timer = window.setTimeout(poll, 2000)
    }
    void poll()
    return () => { controller.abort(); clearTimeout(timer) }
  }, [])
  async function submit(sample = false, from?: Job) {
    setBusy(true); setError('')
    try {
      const job = await outputConflict.submit<Job>('/api/kiyo', { path: from?.input ?? video, model: from?.model ?? model, sensitivity: from?.sensitivity ?? sensitivity, max1080: from?.max1080 ?? max1080, skipCheck: from ? from.skipCheck ?? false : skipCheck, ...(sample ? { sampleStart } : {}) })
      if (!job) return
      setJobs(current => [job, ...current.filter(item => item.id !== job.id)])
    } catch (e) { setError(e instanceof Error ? e.message : 'Kiyo gagal dimulai.') }
    finally { setBusy(false) }
  }
  async function taskAction(id: string, action: 'cancel' | 'remove') {
    setBusy(true); setError('')
    try {
      await responseJSON(await fetch(`/api/kiyo/${id}/${action}`, { method: 'POST' }))
      setJobs(await responseJSON<Job[]>(await fetch('/api/kiyo', { cache: 'no-store' })))
    } catch (e) { setError(e instanceof Error ? e.message : 'Operasi gagal.'); throw e }
    finally { setBusy(false) }
  }

  const visibleJobs = hideCompleted ? jobs.filter(job => job.status !== 'done') : jobs

  return <section className="compress-panel" aria-label="Kiyo LTX">
    <form className="compress-form" onSubmit={event => { event.preventDefault(); void submit() }}>
      <div className="compress-heading"><h2>Kiyo / LTX</h2><span>Kukkiri</span></div>
      <label htmlFor="kiyo-file">Video</label><MediaPicker id="kiyo-file" value={video} disabled={busy} label="Pilih video" accepts={isCompressVideo} onChoose={(path) => { setVideo(path) }} />
      
      <label htmlFor="kiyo-model">Model</label><select id="kiyo-model" value={model} disabled={busy} onChange={event => setModel(event.target.value)}><option value="kiyo-v4">Kiyo v4 · Cepat</option><option value="kiyo-ltx-v1">Kiyo LTX v1 · Detail</option></select>
      <label htmlFor="kiyo-sensitivity">Sensitivitas</label><select id="kiyo-sensitivity" value={sensitivity} disabled={busy} onChange={event => setSensitivity(event.target.value)}><option value="low">Low</option><option value="normal">Normal</option><option value="high">High</option></select>
      <label className="kiyo-limit"><input type="checkbox" checked={max1080} disabled={busy} onChange={event => setMax1080(event.target.checked)} /> Batasi output ke 1080p</label>
      <label className="kiyo-limit"><input type="checkbox" checked={skipCheck} disabled={busy} onChange={event => setSkipCheck(event.target.checked)} /> Lewati pemeriksaan awal</label>
      {model === 'kiyo-ltx-v1' && <p className="compress-hint">LTX lebih lambat pada GPU 12 GB. Persiapan pertama bisa lama.</p>}
      <div className="compress-sample-controls"><label htmlFor="kiyo-sample-start">Sample mulai · detik</label><div className="compress-preset-actions"><Input id="kiyo-sample-start" type="number" min={0} step={1} value={sampleStart} disabled={busy} onChange={event => setSampleStart(Number(event.target.value))} /><Button type="button" variant="outline" disabled={!video || !!jobsError || busy || running || !Number.isFinite(sampleStart) || sampleStart < 0} onClick={() => void submit(true)}>Sample 1 menit</Button></div></div>
      <Button type="submit" disabled={!video || !!jobsError || busy || running}>{busy ? 'Mengirim…' : running ? 'Sedang memproses…' : 'Jalankan'}</Button>
      <p className="compress-hint">Maks. 1 proses bersamaan. File sumber tetap disimpan.</p>{error && <p role="alert" className="destructive">{error}</p>}
    </form>
    <div className="compress-queue"><JobQueueHeading count={visibleJobs.length} hideCompleted={hideCompleted} onHideCompletedChange={setHideCompleted} />{jobsError && <p role="alert" className="destructive">{jobsError}</p>}
      <div className="compress-jobs" aria-label="Daftar job Kiyo">{visibleJobs.map(job => {
        const progress = parseKiyoProgress(job.log ?? '')
        const percent = progress?.percent
        return <article className="compress-job" data-kiyo-id={job.id} key={job.id} data-state={job.status}>
        <div className="compress-job-heading"><div className="job-file"><strong title={job.input}>{job.input.split('/').pop()}</strong><span className="job-source" title={job.input}>{job.sample ? 'Sample · ' : ''}{parent(job.input) || 'Downloads'}</span></div><Badge variant="outline" className="job-status" data-state={job.status}>{status[job.status] ?? job.status}</Badge></div>
          <JobTiming job={job} />
        <p className="compress-hint">{job.model} · {job.sensitivity}{job.max1080 ? ' · ≤1080p' : ''}{job.skipCheck ? ' · Pemeriksaan awal dilewati' : ''}</p>
        {job.sample && <p className="compress-hint">Sample maks. {job.sample.duration} dtk · Mulai {job.sample.start} dtk</p>}
        {active(job) && <div className="kiyo-progress" data-progress-stage={progress?.stage}>
          <div className="compress-job-heading"><span>Total (CLI) · {progress?.label ?? 'Menunggu laporan progres'}</span><span>{percent === undefined ? '—' : `${percent.toFixed(1)}%`}</span></div>
          <div className="compress-progress"><progress max={100} value={percent} aria-label={`Progres Kiyo ${progress?.label ?? 'persiapan'}`} /></div>
          {progress && active(job) && (progress.etaMinutes !== undefined || progress.fps !== undefined) && <p className="compress-hint">{progress.etaMinutes !== undefined ? `${progress.etaInPass ? 'Sisa tahap' : 'Sisa proses'} ≈ ${progress.etaMinutes.toFixed(1)} menit` : ''}{progress.etaMinutes !== undefined && progress.fps !== undefined ? ' · ' : ''}{progress.fps !== undefined ? `${progress.fps} fps` : ''}</p>}
        </div>}
        {job.error && <p className={job.status === 'error' ? 'destructive' : 'compress-hint'}>{job.error}</p>}
        {active(job) && job.log && <details><summary>Log</summary><pre>{job.log}</pre></details>}
        {job.output && <p className="compress-output" title={job.output}>{deletedJobFiles.has(job.id) ? 'File hasil sudah dihapus.' : job.output}</p>}
        <div className="compress-job-actions">
          {active(job) && <ConfirmAction title="Batalkan Kiyo / LTX?" description={`Job ${job.input} akan dihentikan. Progres job ini tidak bisa dilanjutkan dari titik yang sama.`} confirmLabel="Cancel job" onConfirm={() => taskAction(job.id, 'cancel')}><Button variant="outline" size="sm" disabled={busy || job.status === 'cancelling'}>Cancel</Button></ConfirmAction>}
          {job.status === 'done' && !deletedJobFiles.has(job.id) && <>
            <Button variant="outline" size="sm" onClick={() => setPreview(job.output)}>Lihat hasil</Button>
            <Button variant="outline" size="sm" onClick={() => setComparison(job)}>Bandingkan</Button>
            {job.sample && <Button size="sm" disabled={busy || running || !!jobsError} onClick={() => void submit(false, job)}>Jalankan penuh</Button>}
            <Button variant="outline" size="sm" asChild><a href={`/api/files/download?${new URLSearchParams({ path: job.output })}`}>Download</a></Button>
          </>}
          <JobMoreMenu engine="kiyo" id={job.id} output={job.output} hasLog={!active(job) && !!job.log} canRemove={!active(job)} busy={busy} fileDeleted={deletedJobFiles.has(job.id)} onRemove={() => taskAction(job.id, 'remove')} onFileDeleted={() => setDeletedJobFiles(current => new Set([...current, job.id]))} />
        </div>
      </article>
      })}{!visibleJobs.length && jobs.length > 0 && !jobsError && <p className="compress-hint" role="status">Semua job selesai disembunyikan.</p>}{!jobs.length && !jobsError && <JobEmptyState loading={!jobsLoaded} icon={Video01Icon} title="Belum ada proses Kiyo / LTX" description="Pilih video dan model di sebelah kiri, lalu jalankan. Progres dan hasil video akan muncul di sini." pickerId="kiyo-file" label="Pilih video" disabled={busy} />}</div>
    </div>
    {comparison && <Suspense fallback={<p role="status">Memuat pembanding…</p>}><VideoComparison input={comparison.input} output={comparison.output} start={comparison.sample?.start ?? 0} duration={comparison.sample?.duration} onClose={() => setComparison(null)} details={`${comparison.model} · ${comparison.sensitivity}`} /></Suspense>}
    <Dialog.Root open={!!preview} onOpenChange={open => { if (!open) setPreview(null) }}><Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className="file-dialog video-dialog"><Dialog.Title>Hasil Kiyo</Dialog.Title><Dialog.Description className="sr-only">Preview hasil video.</Dialog.Description>{preview && <Suspense fallback={<p role="status">Memuat player…</p>}><VideoPreview key={preview} path={preview} /></Suspense>}<div className="file-dialog-actions"><Dialog.Close asChild><Button variant="outline">Tutup</Button></Dialog.Close></div></Dialog.Content></Dialog.Portal></Dialog.Root>
    {outputConflict.dialog}
  </section>
}
