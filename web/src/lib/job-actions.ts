export function jobFileURL(file: string, href: string) {
  const url = new URL(href)
  url.searchParams.delete('media')
  url.searchParams.delete('video')
  url.searchParams.set('folder', file.split('/').slice(0, -1).join('/'))
  url.searchParams.set('select', file)
  url.hash = 'files'
  return url.href
}

export async function deleteJobFile(file: string) {
  const response = await fetch('/api/files/action', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ action: 'delete', paths: [file] }),
  })
  if (!response.ok) throw new Error('File gagal dihapus. Coba lagi.')
  const result: { completed: string[]; failed: Record<string, string> } = await response.json()
  if (result.failed[file] || !result.completed.includes(file)) throw new Error(result.failed[file] || 'File gagal dihapus.')
}

export type FileInfoEntry = { name: string; size: number; modified: string }

export async function getJobFileInfo(file: string, signal?: AbortSignal): Promise<FileInfoEntry> {
  const folder = file.split('/').slice(0, -1).join('/') || '.'
  const response = await fetch(`/api/files?${new URLSearchParams({ path: folder })}`, { signal, cache: 'no-store' })
  if (!response.ok) throw new Error('Info file tidak tersedia.')
  const entries: FileInfoEntry[] = await response.json()
  const result = entries.find(entry => entry.name === file.split('/').pop())
  if (!result) throw new Error('File tidak ditemukan. Mungkin sudah dipindahkan atau dihapus.')
  return result
}

export type OutputConflict = { code: 'output_exists'; path: string; paths?: string[]; canOverwrite: boolean }
export async function createOutputJob<T>(endpoint: string, payload: object, choose: (conflict: OutputConflict) => Promise<'new' | 'overwrite' | null>): Promise<T | null> {
  let outputPolicy = 'ask'
  for (;;) {
    const response = await fetch(endpoint, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ...payload, outputPolicy }) })
    if (response.ok) return response.json()
    const message = (await response.text()).trim()
    let conflict: OutputConflict | undefined
    try { conflict = JSON.parse(message) } catch { /* Other API errors use plain text. */ }
    if (response.status === 409 && conflict?.code === 'output_exists' && typeof conflict.path === 'string' && typeof conflict.canOverwrite === 'boolean') {
      const choice = await choose(conflict)
      if (!choice) return null
      outputPolicy = choice
    } else throw new Error(message || `Permintaan gagal (${response.status}).`)
  }
}
