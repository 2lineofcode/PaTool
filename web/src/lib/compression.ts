export const isCompressVideo = (name: string) => /\.(mp4|mkv|mov|webm|m4v|avi|ts|mpg|mpeg|ogv)$/i.test(name)
export const compressStatus: Record<string, string> = { QUEUED: 'Menunggu giliran', RUNNING: 'Compressing', PRE_PROCESSING: 'Persiapan', POST_PROCESSING: 'Menyimpan', DONE_SUCCESSFUL: 'Selesai', DONE_ERROR: 'Gagal', DONE_CANCELED: 'Dibatalkan' }

export type CompressionOptions = { engine?: string; container?: 'mp4' | 'mkv'; targetSizeMB?: number; codec: string; mode: string; quality: number; videoBitrate: number; resolution: string; fps: number; audioBitrate: number }
export type CompressionPreset = { id: string; name: string; options: CompressionOptions }
export const builtinCompressionPresets: CompressionPreset[] = [
  { id: 'cpu-x265', name: 'CPU H.265 · CRF 26 · Medium · Audio asli', options: { engine: 'cpu', codec: 'hevc', mode: 'quality', quality: 26, videoBitrate: 2500, resolution: 'original', fps: 0, audioBitrate: -2 } },
  { id: 'balanced', name: 'Seimbang · H.265 CQ 30', options: { codec: 'hevc', mode: 'quality', quality: 30, videoBitrate: 2500, resolution: 'original', fps: 0, audioBitrate: 128 } },
  { id: 'small1080', name: 'Hemat 1080p · 2500 kbps', options: { codec: 'hevc', mode: 'bitrate', quality: 30, videoBitrate: 2500, resolution: '1080', fps: 30, audioBitrate: 96 } },
  { id: 'small720', name: 'Hemat 720p · 1200 kbps', options: { codec: 'hevc', mode: 'bitrate', quality: 32, videoBitrate: 1200, resolution: '720', fps: 30, audioBitrate: 96 } },
  { id: 'av1', name: 'AV1 1080p · 1800 kbps', options: { codec: 'av1', mode: 'bitrate', quality: 32, videoBitrate: 1800, resolution: '1080', fps: 30, audioBitrate: 96 } },
]
export function compressionBytesPerHour(options: CompressionOptions) {
  return (options.videoBitrate + Math.max(0, options.audioBitrate)) * 1000 * 3600 / 8
}

export function sampleFullSize(bytes: number, duration: number, sourceDuration: number) {
  return duration > 0 ? bytes * sourceDuration / duration : 0
}
