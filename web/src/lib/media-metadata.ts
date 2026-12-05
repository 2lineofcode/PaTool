export type MediaMetadata = {
  size: number; duration: number; bitRate: number; format: string
  video?: { codec: string; width: number; height: number; fps: number; pixelFormat: string }
  audio: { codec: string; channels: number; sampleRate: number; bitRate: number }[]
  subtitles: { codec: string; language: string; title: string; default: boolean; forced: boolean }[]
}
const languageNames = new Intl.DisplayNames(['id'], { type: 'language', fallback: 'none' })
export function subtitleLanguage(language: string) {
  if (!language || language.toLowerCase() === 'und') return 'Bahasa tidak diketahui'
  try { return languageNames.of(language) ?? language }
  catch { return language }
}

export function mediaDuration(seconds: number) {
  if (!Number.isFinite(seconds) || seconds <= 0) return '—'
  const value = Math.floor(seconds)
  return [Math.floor(value / 3600), Math.floor(value / 60) % 60, value % 60].map(n => String(n).padStart(2, '0')).join(':')
}
export function mediaBitrate(bits: number) {
  if (!Number.isFinite(bits) || bits <= 0) return '—'
  return bits >= 1e6 ? `${(bits / 1e6).toFixed(2)} Mbps` : `${(bits / 1000).toFixed(0)} kbps`
}

export function mediaResolution(video: MediaMetadata['video']) {
  return video && video.width > 0 && video.height > 0 ? `${video.width} × ${video.height}` : '—'
}

export function videoSummary({ video, bitRate }: MediaMetadata) {
  return [mediaResolution(video), video?.codec?.toUpperCase() || '—', mediaBitrate(bitRate)]
}
