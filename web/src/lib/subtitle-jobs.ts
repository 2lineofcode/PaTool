export const isSubtitleMedia = (name: string) => /\.(mp4|mkv|mov|webm|m4v|avi|ts|mpg|mpeg|ogv|mp3|wav|flac|m4a|aac|ogg|opus|aiff)$/i.test(name)
export const subtitleJobStatus: Record<string, string> = { queued: 'Menunggu giliran', uploading: 'Mengirim media', processing: 'Memproses', cancelled: 'Dibatalkan', done: 'Selesai', error: 'Gagal' }
