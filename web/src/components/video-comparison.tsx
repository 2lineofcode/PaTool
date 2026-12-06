import { useEffect, useRef, useState } from 'react'
import type { ReactNode } from 'react'
import { Dialog } from 'radix-ui'
import videojs from 'video.js'
import type Player from 'video.js/dist/types/player'
import 'video.js/dist/video-js.css'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { videoType } from '@/lib/subtitles'
import { comparisonDuration, comparisonSeek } from '@/lib/video-comparison'
import { mediaDuration } from '@/lib/media-metadata'

type Props = {
  input: string; output: string; start?: number; duration?: number; details?: ReactNode
  fileNames?: [string, string]
  onClose: () => void
  onCloseAutoFocus?: (event: Event) => void
}
const stream = (path: string) => `/api/files/stream?${new URLSearchParams({ path })}`
function ComparisonPlayer({ input, output, start = 0, duration, fileNames }: Props) {
  const [leftName, rightName] = fileNames ?? ['Asli', 'Hasil']
  const left = useRef<HTMLDivElement>(null), right = useRef<HTMLDivElement>(null)
  const controls = useRef<{ toggle: () => void; seek: (time: number) => void; audio: (side: string) => void } | null>(null)
  const [ready, setReady] = useState(false), [playing, setPlaying] = useState(false), [waiting, setWaiting] = useState(false)
  const [time, setTime] = useState(0), [length, setLength] = useState(0), [error, setError] = useState('')
  const [audio, setAudio] = useState('result')
  useEffect(() => {
    let disposed = false, wanted = false, pending = false, initialized = false, failed = false, windowLength = 0
    const paths = [input, output], containers = [left.current!, right.current!]
    const players = containers.map((container, index) => {
      const element = document.createElement('video-js'); container.appendChild(element)
      return videojs(element, { controls: false, fluid: true, aspectRatio: '16:9', preload: 'auto', muted: index === 0, sources: [{ src: stream(paths[index]), type: videoType(paths[index]) ?? 'video/mp4' }] })
    })
    const source = players[0], result = players[1], blocked = new Set<Player>()
    const pause = () => players.forEach(player => player.pause())
    const available = () => initialized && !failed && !blocked.size && players.every(player => player.readyState() >= 3 && !player.seeking())
    function fail(message: string) {
      if (disposed) return
      failed = true; wanted = false; pause(); setPlaying(false); setWaiting(false); setReady(false); setError(message)
    }
    function resume() {
      if (disposed || !wanted || pending || failed) return
      if (!available()) { setWaiting(true); return }
      setWaiting(false); pending = true
      Promise.all(players.map(player => player.play())).catch((error: unknown) => {
        if (error && typeof error === 'object' && 'name' in error && error.name === 'AbortError') return
        if (!disposed && wanted && available()) fail('Video tidak bisa diputar. Periksa dukungan codec browser.')
      }).finally(() => {
        pending = false
        if (disposed) return
        if (!wanted) pause()
        else if (available() && players.some(player => player.paused())) resume()
      })
    }
    function stop() { wanted = false; pause(); setPlaying(false); setWaiting(false) }
    function seek(value: number) {
      if (!initialized || failed) return
      const target = comparisonSeek(value, windowLength)
      pause(); source.currentTime(start + target); result.currentTime(target); setTime(target)
      if (target >= windowLength) stop()
      else if (wanted) resume()
    }
    function initialize() {
      if (initialized || failed || !players.every(player => player.readyState() >= 1)) return
      // Video.js may not have cached duration during loadedmetadata yet.
      windowLength = comparisonDuration(source.el().querySelector('video')?.duration ?? 0, result.el().querySelector('video')?.duration ?? 0, start, duration)
      if (!windowLength) { fail('Durasi kedua video tidak bisa dibandingkan.'); return }
      initialized = true; setLength(windowLength); setReady(true)
      source.currentTime(start); result.currentTime(0)
    }
    players.forEach((player, index) => {
      player.on('loadedmetadata', initialize)
      player.on('error', () => fail(`Video ${index === 0 ? leftName : rightName} tidak bisa dibuka. File mungkin tidak tersedia atau codec tidak didukung browser.`))
      player.on('waiting', () => { blocked.add(player); if (wanted) { pause(); setWaiting(true) } })
      player.on('seeking', () => { if (wanted) { pause(); setWaiting(true) } })
      const continuePlayback = () => { blocked.delete(player); if (wanted) resume() }
      player.on('canplay', continuePlayback); player.on('seeked', continuePlayback)
      player.on('ended', stop)
    })
    result.on('timeupdate', () => {
      if (!initialized || disposed) return
      const current = comparisonSeek(result.currentTime() ?? 0, windowLength); setTime(current)
      if (wanted && current >= windowLength - .025) { stop(); return }
      if (wanted && !players.some(player => player.seeking()) && Math.abs((source.currentTime() ?? 0) - (start + current)) > .25) source.currentTime(start + current)
    })
    controls.current = {
      toggle: () => {
        if (!initialized || failed) return
        if (wanted) { stop(); return }
        if ((result.currentTime() ?? 0) >= windowLength - .025) seek(0)
        wanted = true; setPlaying(true); resume()
      },
      seek,
      audio: side => { source.muted(side !== 'source'); result.muted(side !== 'result') },
    }
    return () => { disposed = true; wanted = false; controls.current = null; players.forEach(player => player.dispose()) }
  }, [input, output, start, duration, leftName, rightName])
  const loading = !ready && !error
  return <>
    {loading && <span className="sr-only" role="status">Memuat video perbandingan…</span>}
    <div className="comparison-screens">
      <section>
        <h3 className="wrap-anywhere">{leftName}{start > 0 ? ` · mulai ${mediaDuration(start)}` : ''}</h3>
        <div className="relative aspect-video"><div ref={left} />{loading && <Skeleton className="pointer-events-none absolute inset-0" />}</div>
      </section>
      <section>
        <h3 className="wrap-anywhere">{rightName}</h3>
        <div className="relative aspect-video"><div ref={right} />{loading && <Skeleton className="pointer-events-none absolute inset-0" />}</div>
      </section>
    </div>
    {error && <p className="destructive" role="alert">{error}</p>}
    <div className="comparison-controls"><Button type="button" disabled={!ready} onClick={() => controls.current?.toggle()}>{playing ? 'Pause' : 'Play'}</Button><span className="comparison-time">{mediaDuration(time) === '—' ? '00:00:00' : mediaDuration(time)} / {mediaDuration(length)}</span><label htmlFor="comparison-audio">Audio</label><select id="comparison-audio" value={audio} onChange={event => { setAudio(event.target.value); controls.current?.audio(event.target.value) }}><option value="result">{fileNames ? 'Kanan' : 'Hasil'}</option><option value="source">{fileNames ? 'Kiri' : 'Asli'}</option><option value="none">Mute</option></select>{waiting && <span role="status" className="compress-hint">Buffering…</span>}</div>
    <input className="comparison-seek" aria-label="Posisi perbandingan" type="range" min={0} max={length || 1} step={.05} value={time} disabled={!ready} onChange={event => controls.current?.seek(Number(event.target.value))} />
  </>
}
export function VideoComparison(props: Props) {
  return <Dialog.Root open onOpenChange={open => { if (!open) props.onClose() }}><Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className="file-dialog comparison-dialog" onCloseAutoFocus={props.onCloseAutoFocus}>
    <Dialog.Title>Bandingkan video</Dialog.Title><Dialog.Description>Play dan seek bersama. Perbandingan dibatasi durasi yang tersedia di kedua video.</Dialog.Description>
    {props.details && <p className="compress-hint comparison-details">{props.details}</p>}
    <ComparisonPlayer {...props} />
    <div className="file-dialog-actions"><Button type="button" variant="ghost" asChild><a href={`/api/files/download?${new URLSearchParams({ path: props.input })}`}>{props.fileNames ? 'Download kiri' : 'Download asli'}</a></Button><Button type="button" variant="ghost" asChild><a href={`/api/files/download?${new URLSearchParams({ path: props.output })}`}>{props.fileNames ? 'Download kanan' : 'Download hasil'}</a></Button><Dialog.Close asChild><Button type="button" variant="outline">Tutup</Button></Dialog.Close></div>
  </Dialog.Content></Dialog.Portal></Dialog.Root>
}
