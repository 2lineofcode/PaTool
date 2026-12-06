import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { useEffect, useRef, useState } from 'react'
import videojs from 'video.js'
import type Player from 'video.js/dist/types/player'
import 'video.js/dist/video-js.css'
import { Button } from '@/components/ui/button'
import { subtitleToVtt, videoType } from '@/lib/subtitles'

type Subtitle = { name: string; path: string; size: number }
export function VideoPreview({ path }: { path: string }) {
  const container = useRef<HTMLDivElement>(null)
  const player = useRef<Player | null>(null)
  const remoteTrack = useRef<ReturnType<Player['addRemoteTextTrack']> | null>(null)
  const subtitleInput = useRef<HTMLInputElement>(null)
  const blob = useRef<string | null>(null)
  const loadRequest = useRef<AbortController | null>(null)
  const [subtitles, setSubtitles] = useState<Subtitle[]>([])
  const [loadedVideo, setLoadedVideo] = useState('')
  const [listedSubtitles, setListedSubtitles] = useState('')
  const [error, setError] = useState('')
  const [label, setLabel] = useState('Tanpa subtitle')
  const [choice, setChoice] = useState('')
  const [loading, setLoading] = useState(false)
  useEffect(() => {
    const element = document.createElement('video-js')
    element.classList.add('vjs-big-play-centered')
    container.current!.appendChild(element)
    const instance = videojs(element, { controls: true, fluid: true, aspectRatio: '16:9', preload: 'metadata', playbackRates: [0.5, 1, 1.25, 1.5, 2], html5: { nativeTextTracks: false }, sources: [{ src: `/api/files/stream?${new URLSearchParams({ path })}`, type: videoType(path)! }] })
    player.current = instance
    instance.on('loadedmetadata', () => setLoadedVideo(path))
    instance.on('error', () => {
      setLoadedVideo(path)
      setError('Video tidak bisa diputar. Codec file mungkin tidak didukung browser.')
    })
    return () => {
      loadRequest.current?.abort(); instance.dispose(); player.current = null; remoteTrack.current = null
      if (blob.current) { URL.revokeObjectURL(blob.current); blob.current = null }
    }
  }, [path])
  useEffect(() => {
    const controller = new AbortController()
    const folder = path.includes('/') ? path.slice(0, path.lastIndexOf('/')) : ''
    fetch(`/api/files?${new URLSearchParams({ path: folder || '.' })}`, { signal: controller.signal }).then(async response => {
      if (!response.ok) throw new Error()
      const entries: { name: string; directory: boolean; size: number }[] = await response.json()
      if (!controller.signal.aborted) setSubtitles(entries.filter(entry => !entry.directory && /\.(srt|vtt)$/i.test(entry.name)).map(entry => ({ name: entry.name, size: entry.size, path: [folder, entry.name].filter(Boolean).join('/') })))
    }).catch(() => { if (!controller.signal.aborted) setError('Daftar subtitle tidak bisa dimuat. Subtitle lokal tetap bisa dipilih.') })
      .finally(() => { if (!controller.signal.aborted) setListedSubtitles(path) })
    return () => controller.abort()
  }, [path])
  function clearSubtitle() {
    const instance = player.current
    if (instance) {
      if (remoteTrack.current) instance.removeRemoteTextTrack(remoteTrack.current)
      remoteTrack.current = null
    }
    if (blob.current) { URL.revokeObjectURL(blob.current); blob.current = null }
  }
  function attach(text: string, name: string) {
    if (!player.current) return
    const vtt = subtitleToVtt(text)
    clearSubtitle()
    blob.current = URL.createObjectURL(new Blob([vtt], { type: 'text/vtt' }))
    const instance = player.current
    if (!instance) return
    const track = instance.addRemoteTextTrack({ kind: 'subtitles', label: name, srclang: 'und', src: blob.current, default: true }, false) as ReturnType<Player['addRemoteTextTrack']> & { track: TextTrack }
    remoteTrack.current = track
    track.addEventListener('load', () => { if (!instance.isDisposed()) track.track.mode = 'showing' })
    track.addEventListener('error', () => setError('Subtitle tidak bisa dibaca. Periksa format SRT/VTT.'))
    track.track.mode = 'showing'
    setLabel(name); setError('')
  }
  async function serverSubtitle(value: string) {
    loadRequest.current?.abort()
    setChoice(value)
    if (!value) { clearSubtitle(); setLabel('Tanpa subtitle'); setLoading(false); setError(''); return }
    const entry = subtitles.find(item => item.path === value)
    if (!entry) return
    if (entry.size > 5 * 1024 * 1024) { setError('Subtitle maksimal 5 MiB.'); return }
    const controller = new AbortController(); loadRequest.current = controller; setLoading(true)
    try {
      const response = await fetch(`/api/files/download?${new URLSearchParams({ path: entry.path })}`, { signal: controller.signal })
      if (!response.ok) throw new Error('Subtitle tidak bisa dimuat.')
      const text = await response.text()
      if (!controller.signal.aborted) attach(text, entry.name)
    } catch (e) { if (!controller.signal.aborted) setError(e instanceof Error ? e.message : 'Subtitle gagal dimuat.') }
    finally { if (!controller.signal.aborted) setLoading(false) }
  }
  async function localSubtitle(file: File) {
    loadRequest.current?.abort(); setLoading(false)
    const controller = new AbortController(); loadRequest.current = controller
    if (file.size > 5 * 1024 * 1024) { setError('Subtitle maksimal 5 MiB.'); return }
    try { const text = await file.text(); if (!controller.signal.aborted) { attach(text, file.name); setChoice('local') } }
    catch (e) { setError(e instanceof Error ? e.message : 'Subtitle gagal dimuat.') }
  }
  return <div className="video-preview">
    <div className="relative aspect-video">
      <div ref={container} data-vjs-player />
      {loadedVideo !== path && <LoadingSkeleton label="Memuat video…" className="pointer-events-none absolute inset-0">
        <Skeleton className="size-full" />
      </LoadingSkeleton>}
    </div>
    <div className="subtitle-toolbar">
      {listedSubtitles === path ? <>
        <label htmlFor="video-subtitle">Subtitle</label>
        <select id="video-subtitle" value={choice} onChange={event => void serverSubtitle(event.target.value)}><option value="">Tanpa subtitle</option>{choice === 'local' && <option value="local">{label}</option>}{subtitles.map(item => <option key={item.path} value={item.path}>{item.name}</option>)}</select>
      </> : <LoadingSkeleton label="Memuat daftar subtitle…"><Skeleton className="h-8 w-32" /></LoadingSkeleton>}
      <Button variant="outline" onClick={() => subtitleInput.current?.click()}>Load SRT / VTT</Button>
      <input ref={subtitleInput} type="file" hidden accept=".srt,.vtt" aria-label="Load subtitle lokal" onChange={event => { const file = event.target.files?.[0]; event.target.value = ''; if (file) void localSubtitle(file) }} />
    </div>
    {loading ? <LoadingSkeleton label="Memuat subtitle…" className="subtitle-state">
      <Skeleton className="h-3 w-28" />
    </LoadingSkeleton> : <p className="subtitle-state" role="status">{label}</p>}
    {error && <p className="destructive" role="alert">{error}</p>}
  </div>
}
