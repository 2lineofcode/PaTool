import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { useEffect, useState } from 'react'
import { Dialog } from 'radix-ui'
import { HugeiconsIcon } from '@hugeicons/react'
import { InformationCircleIcon } from '@hugeicons/core-free-icons'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { downloadBytes } from '@/lib/downloads'
import { bitrateComparison, bitrateComparisonLabel, mediaDuration, mediaBitrate, mediaResolution, subtitleLanguage, videoSummary } from '@/lib/media-metadata'
import type { MediaMetadata as Metadata } from '@/lib/media-metadata'

export function MediaMetadata({ path, summary = false, compact = false, fileDetails = false, sourceBitrate, onSourceBitrate }: {
  path: string
  summary?: boolean
  compact?: boolean
  fileDetails?: boolean
  sourceBitrate?: number
  onSourceBitrate?: (path: string, bitrate?: number) => void
}) {
  const [result, setResult] = useState<{ path: string; data?: Metadata; error?: string } | null>(null)
  const [reload, setReload] = useState(0)
  useEffect(() => {
    const controller = new AbortController()
    setResult(null)
    onSourceBitrate?.(path)
    fetch(`/api/files/metadata?${new URLSearchParams({ path })}`, { cache: 'no-store', signal: controller.signal })
      .then(async response => { if (!response.ok) throw new Error((await response.text()).trim() || 'Metadata tidak tersedia.'); return response.json() as Promise<Metadata> })
      .then(data => {
        if (controller.signal.aborted) return
        setResult({ path, data })
        onSourceBitrate?.(path, data.bitRate)
      })
      .catch(e => { if (!controller.signal.aborted) setResult({ path, error: e.message }) })
    return () => controller.abort()
  }, [path, reload, onSourceBitrate])
  if (compact) {
    if (!result || result.path !== path) return <LoadingSkeleton label="Membaca metadata…" className="workflow-node-facts grid gap-2">
      {[1, 2, 3, 4].map(row => <div className="flex justify-between" key={row}>
        <Skeleton className="h-2.5 w-10" /><Skeleton className="h-2.5 w-14" />
      </div>)}
    </LoadingSkeleton>
    if (!result.data) return <p className="workflow-node-hint">Metadata tidak tersedia</p>
    const { video, bitRate, size } = result.data
    const comparison = bitrateComparison(bitRate, sourceBitrate)
    return <dl className="workflow-node-facts" aria-label="Metadata video">
      <div><dt>Codec</dt><dd>{video?.codec?.toUpperCase() || '—'}</dd></div>
      <div><dt>Resolusi</dt><dd>{mediaResolution(video)}</dd></div>
      <div><dt>Bitrate</dt><dd data-bitrate-tone={onSourceBitrate && bitRate > 0 ? 'source' : comparison}
        title={bitrateComparisonLabel(comparison, sourceBitrate)}>{mediaBitrate(bitRate)}</dd></div>
      <div><dt>Ukuran</dt><dd>{downloadBytes(size)}</dd></div>
    </dl>
  }
  if (!result || result.path !== path) return <LoadingSkeleton label="Membaca metadata…" className={summary ? 'flex gap-2' : 'media-metadata'}>
    {Array.from({ length: summary ? 3 : 6 }, (_, row) => <div className="grid gap-2" key={row}>
      {!summary && <Skeleton className="h-2.5 w-12" />}
      <Skeleton className={summary ? 'h-5 w-12 rounded-full' : 'h-3 w-16'} />
    </div>)}
  </LoadingSkeleton>
  if (summary) return result.data
    ? <div className="job-detail shrink-0" role="status" aria-label="Ringkasan video" title={`Downloads/${path}`}>
      {videoSummary(result.data).map((label, index) => <Badge key={index} variant="secondary">{label}</Badge>)}
    </div>
    : <p className="compress-hint media-picker-path" role="status" title={`Downloads/${path}`}>Metadata video tidak tersedia.</p>
  if (!result.data) return <div className="media-metadata-error"><p className="compress-hint" role="status">{result.error}</p><Button type="button" variant="ghost" size="sm" onClick={() => setReload(current => current + 1)}>Coba lagi</Button></div>
  const data = result.data, video = data.video
  const codec = video?.codec?.toUpperCase() || '—'
  const bitrate = mediaBitrate(data.bitRate)
  return <dl className="media-metadata" aria-label="Metadata media">
    <div><dt>Durasi</dt><dd>{mediaDuration(data.duration)}</dd></div>
    {!fileDetails && <div><dt>Ukuran</dt><dd>{downloadBytes(data.size)}</dd></div>}
    {video && <>
      <div><dt>Resolusi</dt><dd>{mediaResolution(video)}</dd></div>
      <div><dt>FPS</dt><dd>{video.fps > 0 ? Number(video.fps.toFixed(2)) : '—'}</dd></div>
      <div><dt>Codec video</dt><dd title={video.pixelFormat}>{fileDetails ? <Badge variant="secondary">{codec}</Badge> : codec}</dd></div>
    </>}
    <div><dt>Bitrate total</dt><dd>{fileDetails ? <Badge variant="secondary">{bitrate}</Badge> : bitrate}</dd></div>
    <div className="media-metadata-audio"><dt>Audio</dt><dd>{data.audio.length ? data.audio.map((audio, index) => <span key={index}>{data.audio.length > 1 ? `${index + 1}. ` : ''}{audio.codec?.toUpperCase() || '—'}{audio.channels > 0 ? ` · ${audio.channels} ch` : ''}{audio.sampleRate > 0 ? ` · ${audio.sampleRate / 1000} kHz` : ''}{audio.bitRate > 0 ? ` · ${mediaBitrate(audio.bitRate)}` : ''}</span>) : 'Tanpa audio'}</dd></div>
    {video && <div className="media-metadata-subtitles"><dt>Subtitle</dt><dd>
      {data.subtitles?.length ? data.subtitles.map((track, index) => {
        const codec = track.codec === 'subrip' ? 'SubRip' : track.codec === 'mov_text' ? 'Timed Text' : track.codec?.toUpperCase()
        return <span key={index}>{[
          `${index + 1}. ${subtitleLanguage(track.language)}`, track.title, codec,
          track.default && 'Default', track.forced && 'Forced',
        ].filter(Boolean).join(' · ')}</span>
      }) : 'Tidak ada subtitle'}
    </dd></div>}
  </dl>
}

export function MediaInfoDialog({ path }: { path: string }) {
  return <Dialog.Root>
    <Dialog.Trigger asChild><Button type="button" variant="ghost" size="icon" aria-label="Info media" title="Info media"><HugeiconsIcon icon={InformationCircleIcon} size={19} /></Button></Dialog.Trigger>
    <Dialog.Portal><Dialog.Overlay className="file-dialog-overlay" /><Dialog.Content className="file-dialog">
      <Dialog.Title>Info media</Dialog.Title><Dialog.Description className="media-info-path">Downloads/{path}</Dialog.Description>
      <MediaMetadata path={path} />
      <div className="file-dialog-actions"><Dialog.Close asChild><Button type="button" variant="outline">Tutup</Button></Dialog.Close></div>
    </Dialog.Content></Dialog.Portal>
  </Dialog.Root>
}
