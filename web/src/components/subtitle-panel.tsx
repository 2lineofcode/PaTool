import { useStoredPreference } from '@/lib/use-stored-preference'
import { useOutputConflict } from '@/components/use-output-conflict'
import { JobCardActions } from '@/components/job-card-actions'
import { SubtitleIcon } from '@hugeicons/core-free-icons'
import { JobCardHeading } from '@/components/job-card-heading'
import { JobEmptyState } from '@/components/job-empty-state'
import { JobQueueHeading, useHideCompleted } from '@/components/job-queue-heading'
import { useEffect, useState } from 'react'
import { Dialog } from 'radix-ui'
import { MediaPicker } from '@/components/media-picker'
import { Button } from '@/components/ui/button'
import { ConfirmAction } from '@/components/confirm-action'
import { SubtitleViewer } from '@/components/subtitle-viewer'
import { isSubtitleMedia, subtitleJobStatus } from '@/lib/subtitle-jobs'
import { downloadBytes } from '@/lib/downloads'

import { JobTiming } from '@/components/job-timing'
import type { JobTimes } from '@/components/job-timing'

type Job = JobTimes & {
  id: string; input: string; language: string; mode: string; status: string; uploaded: number; size: number
  output?: string; outputSize?: number; englishOutput?: string; englishOutputSize?: number; error?: string; hasLog?: boolean
}
const initialMedia = () => new URLSearchParams(location.search).get('media') ?? ''
const active = (job: Job) => ['queued', 'uploading', 'processing'].includes(job.status)
async function responseJSON<T>(response: Response): Promise<T> {
  if (!response.ok) throw new Error((await response.text()).trim() || `Permintaan gagal (${response.status}).`)
  return response.json()
}
export function SubtitlePanel() {
  const outputConflict = useOutputConflict()
  const [media, setMedia] = useState(initialMedia)
  const [language, setLanguage] = useStoredPreference('patool-subtitle-language', 'ja')
  const [mode, setMode] = useStoredPreference('patool-subtitle-mode', 'en')
  const [jobs, setJobs] = useState<Job[]>([])
  const [hideCompleted, setHideCompleted] = useHideCompleted('subtitle')
  const [deletedJobFiles, setDeletedJobFiles] = useState<Set<string>>(() => new Set())
  const [jobsLoaded, setJobsLoaded] = useState(false)
  const [jobsError, setJobsError] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [preview, setPreview] = useState<{ path: string; size: number } | null>(null)
  useEffect(() => {
    const controller = new AbortController()
    let timer: number
    async function poll() {
      try {
        const result = await responseJSON<Job[]>(await fetch('/api/subtitles', { signal: controller.signal, cache: 'no-store' }))
        if (!controller.signal.aborted) { setJobs(result); setJobsLoaded(true); setJobsError('') }
      } catch (e) { if (!controller.signal.aborted) setJobsError(e instanceof Error ? e.message : 'Status tidak tersedia.') }
      if (!controller.signal.aborted) timer = window.setTimeout(poll, 2000)
    }
    void poll()
    return () => { controller.abort(); clearTimeout(timer) }
  }, [])
  async function submit(from?: Job) {
    setBusy(true); setError('')
    try {
      const job = await outputConflict.submit<Job>('/api/subtitles', { path: from?.input ?? media, language: from?.language ?? language, mode: from?.mode ?? mode })
      if (!job) return
      setJobs(current => [job, ...current.filter(item => item.id !== job.id)])
    } catch (e) { setError(e instanceof Error ? e.message : 'Subtitle gagal dimulai.') }
    finally { setBusy(false) }
  }
  async function taskAction(id: string, action: 'cancel' | 'remove') {
    setBusy(true); setError('')
    try {
      await responseJSON(await fetch(`/api/subtitles/${id}/${action}`, { method: 'POST' }))
      if (action === 'remove') setJobs(current => current.filter(job => job.id !== id))
      else setJobs(await responseJSON<Job[]>(await fetch('/api/subtitles', { cache: 'no-store' })))
    } catch (e) { setError(e instanceof Error ? e.message : 'Operasi gagal.'); throw e }
    finally { setBusy(false) }
  }

  const filteredJobs = hideCompleted ? jobs.filter(job => job.status !== 'done') : jobs
  const visibleJobs = [...filteredJobs.filter(active).reverse(), ...filteredJobs.filter(job => !active(job))]

  return <section className="compress-panel" aria-label="Whisper subtitle">
    <form className="compress-form" onSubmit={event => { event.preventDefault(); void submit() }}>
      <div className="compress-heading"><h2>Subtitle</h2></div>
      <label htmlFor="subtitle-file">Video / audio</label><MediaPicker id="subtitle-file" value={media} disabled={busy} label="Pilih video / audio" accepts={isSubtitleMedia} onChoose={(path) => { setMedia(path) }} />
      
      <label htmlFor="subtitle-source">Bahasa sumber</label><select id="subtitle-source" value={language} disabled={busy} onChange={event => { setLanguage(event.target.value); if (event.target.value !== 'ja' && mode === 'id') setMode('original') }}><option value="auto">Deteksi otomatis</option><option value="ja">Jepang</option><option value="en">English</option><option value="id">Indonesia</option></select>
      <label htmlFor="subtitle-language">Output SRT</label><select id="subtitle-language" value={mode} disabled={busy} onChange={event => setMode(event.target.value)}><option value="original">Bahasa asli</option><option value="en">English</option>{language === 'ja' && <option value="id">English + Indonesia · JP → EN + ID</option>}</select>
      {mode === 'id' && <p className="compress-hint">Whisper membuat SRT Inggris. Hy-MT2 menerjemahkannya ke Indonesia. Kedua SRT disimpan.</p>}
      <Button type="submit" disabled={!media || busy || !!jobsError}>{busy ? 'Mengirim…' : 'Antrekan subtitle'}</Button>
      <p className="compress-hint">Subtitle diproses satu per satu sesuai urutan masuk.</p>
      {error && <p className="destructive" role="alert">{error}</p>}
    </form>
    <div className="compress-queue"><JobQueueHeading count={visibleJobs.length} hideCompleted={hideCompleted} onHideCompletedChange={setHideCompleted} />{jobsError && <p className="destructive" role="alert">{jobsError}</p>}
      <div className="compress-jobs" aria-label="Daftar subtitle">{visibleJobs.map(job => <article className="compress-job" key={job.id} data-subtitle-id={job.id} data-state={job.status}>
        <JobCardHeading input={job.input} detail={[`${job.language === 'auto' ? 'Auto' : job.language.toUpperCase()} → ${job.mode === 'original' ? 'Bahasa asli' : job.mode === 'id' && (active(job) || job.englishOutput) ? 'EN + ID' : job.mode.toUpperCase()}`]} icon={SubtitleIcon} status={job.status} statusLabel={subtitleJobStatus[job.status] ?? job.status} />
          <JobTiming job={job} />
        {job.status === 'uploading' && <div className="compress-progress"><progress max={job.size} value={job.uploaded} aria-label="Progres pengiriman media" /><span>{Math.min(100, job.uploaded / job.size * 100).toFixed(0)}%</span></div>}
        {job.status === 'processing' && <div className="compress-progress"><progress aria-label="Whisper sedang memproses" /></div>}
        {job.status === 'uploading' && <p className="compress-hint">{downloadBytes(job.uploaded)} / {downloadBytes(job.size)}</p>}
        {job.status === 'processing' && <p className="compress-hint">{job.mode === 'id' ? 'Transkripsi dan terjemahan' : 'Transkripsi'} · Persentase tidak tersedia dari Whisper.</p>}
        {job.error && <p role="alert" className="destructive">{job.error}</p>}
        {job.englishOutput && <p className="compress-output" title={job.englishOutput}>{job.englishOutput}</p>}
        {job.output && <p className="compress-output" title={job.output}>{deletedJobFiles.has(job.id) ? 'File hasil sudah dihapus.' : job.output}</p>}
        <div className="compress-job-actions">
          {job.status === 'error' && <Button type="button" variant="outline" size="sm" disabled={busy} onClick={() => void submit(job)}>Coba lagi</Button>}
          {job.status === 'queued' && <ConfirmAction title="Batalkan subtitle?" description={`${job.input} akan dikeluarkan dari antrean.`} confirmLabel="Batalkan job" onConfirm={() => taskAction(job.id, 'cancel')}><Button variant="outline" size="sm" disabled={busy}>Batalkan</Button></ConfirmAction>}
          {job.englishOutput && <>
            <Button variant="outline" size="sm" onClick={() => setPreview({ path: job.englishOutput!, size: job.englishOutputSize ?? 0 })}>Lihat EN</Button>
            <Button variant="outline" size="sm" asChild><a href={`/api/files/download?${new URLSearchParams({ path: job.englishOutput })}`}>Download EN</a></Button>
          </>}
          {job.output && !deletedJobFiles.has(job.id) && <>
            <Button variant="outline" size="sm" onClick={() => setPreview({ path: job.output!, size: job.outputSize ?? 0 })}>{job.englishOutput ? 'Lihat ID' : 'Lihat hasil'}</Button>
            <Button variant="outline" size="sm" asChild><a href={`/api/files/download?${new URLSearchParams({ path: job.output })}`}>{job.englishOutput ? 'Download ID' : 'Download SRT'}</a></Button>
          </>}
          <JobCardActions engine="subtitle" id={job.id} output={job.output} outputLabel={job.englishOutput && job.output ? 'ID' : undefined} hasLog={!!job.hasLog} canRemove={!active(job)} busy={busy} fileDeleted={deletedJobFiles.has(job.id)} onRemove={() => taskAction(job.id, 'remove')} onFileDeleted={() => setDeletedJobFiles(current => new Set([...current, job.id]))} />
        </div>
      </article>)}{!visibleJobs.length && jobs.length > 0 && !jobsError && <p className="compress-hint" role="status">Semua job selesai disembunyikan.</p>}{!jobs.length && !jobsError && <JobEmptyState loading={!jobsLoaded} icon={SubtitleIcon} title="Belum ada subtitle" description="Pilih video atau audio, atur bahasa, lalu buat subtitle. Hasil SRT akan muncul di sini." pickerId="subtitle-file" label="Pilih video / audio" disabled={busy} />}</div>
    </div>
    <Dialog.Root open={!!preview} onOpenChange={open => { if (!open) setPreview(null) }}><Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className="file-dialog subtitle-dialog"><Dialog.Title>{preview?.path.split('/').pop()}</Dialog.Title><Dialog.Description className="sr-only">Preview hasil subtitle.</Dialog.Description>{preview && <SubtitleViewer key={preview.path} path={preview.path} size={preview.size} />}<div className="file-dialog-actions"><Dialog.Close asChild><Button variant="outline">Tutup</Button></Dialog.Close></div></Dialog.Content></Dialog.Portal></Dialog.Root>
    {outputConflict.dialog}
  </section>
}
