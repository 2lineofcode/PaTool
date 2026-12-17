export function downloadBytes(bytes: number) {
  if (!Number.isFinite(bytes) || bytes < 0) return '—'
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
  let index = 0
  while (bytes >= 1024 && index < units.length - 1) { bytes /= 1024; index++ }
  return `${bytes.toFixed(index ? 1 : 0)} ${units[index]}`
}

export function fileTotalSize(bytes?: number | null) {
  if (bytes == null || !Number.isFinite(bytes) || bytes < 0) return '—'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let index = 0
  while (bytes >= 1000 && index < units.length - 1) {
    bytes /= 1000
    index++
  }
  return `(${bytes.toFixed(index ? 1 : 0)}${units[index]})`
}
