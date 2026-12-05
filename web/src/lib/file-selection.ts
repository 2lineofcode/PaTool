export type FileView = 'tree' | 'grid' | 'list' | 'columns'

export function fileShortcut(event: Pick<KeyboardEvent, 'key' | 'metaKey' | 'ctrlKey' | 'altKey' | 'shiftKey' | 'repeat' | 'isComposing'>) {
  if (event.repeat || event.isComposing || event.ctrlKey || event.altKey || event.shiftKey) return
  const key = event.key.toLowerCase()
  if (event.metaKey) {
    if (key === 'delete' || key === 'backspace') return 'delete'
    if (key === 'c') return 'preview'
    return
  }
  if (key === 'i') return 'info'
  if (key === 'r') return 'rename'
  if (key === 'd') return 'download'
}

export function parseFileView(value: string | null): FileView {
  return value === 'tree' || value === 'grid' || value === 'columns' ? value : 'list'
}
export function selectFiles(current: string[], clicked: string, visible: string[], anchor: string, toggle: boolean, range: boolean) {
  if (range && visible.includes(anchor) && visible.includes(clicked)) {
    const [start, end] = [visible.indexOf(anchor), visible.indexOf(clicked)].sort((a, b) => a - b)
    const selection = visible.slice(start, end + 1)
    return toggle ? [...new Set([...current, ...selection])] : selection
  }
  return toggle ? current.includes(clicked) ? current.filter(path => path !== clicked) : [...current, clicked] : [clicked]
}
export function topLevelPaths(paths: string[]) {
  return [...new Set(paths)].filter(path => !paths.some(parent => parent !== path && path.startsWith(parent + '/')))
}

export function trashFolderContents<T extends { path: string }>(items: T[], folder: string, search: string) {
  const query = search.trim().toLowerCase()
  if (query) return { folders: [], entries: items.filter(item => item.path.toLowerCase().includes(query)) }

  const prefix = folder ? `${folder}/` : ''
  const counts = new Map<string, number>()
  const entries: T[] = []
  for (const item of items) {
    if (!item.path.startsWith(prefix)) continue
    const relative = item.path.slice(prefix.length)
    const slash = relative.indexOf('/')
    if (slash === -1) {
      entries.push(item)
    } else {
      const name = relative.slice(0, slash)
      counts.set(name, (counts.get(name) ?? 0) + 1)
    }
  }
  const folders = Array.from(counts, ([name, count]) => ({ name, count, path: prefix + name }))
  folders.sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true }))
  return { folders, entries }
}

export function pathsToMove(paths: string[], folder: string) {
  if (paths.some(path => folder === path || folder.startsWith(path + '/'))) return []
  return paths.filter(path => path.slice(0, Math.max(0, path.lastIndexOf('/'))) !== folder)
}

export type FileFilter = 'all' | 'video' | 'audio' | 'subtitle' | 'image' | 'folder' | 'other'
type FileEntry = { name: string; directory: boolean }

function mediaKind(extension: string) {
  if (/^(mp4|mkv|mov|webm|m4v|avi|ts|mpg|mpeg|ogv)$/.test(extension)) return 'video'
  if (/^(mp3|wav|flac|m4a|aac|ogg|opus|aiff)$/.test(extension)) return 'audio'
  if (/^(srt|vtt|ass|ssa|sub)$/.test(extension)) return 'subtitle'
  if (/^(jpg|jpeg|png|gif|webp|avif|svg|bmp|tif|tiff|heic)$/.test(extension)) return 'image'
}

export function fileKind(item: FileEntry) {
  if (item.directory) return 'folder'
  const extension = /\.([^.]+)$/.exec(item.name)?.[1].toLowerCase() ?? ''
  const media = mediaKind(extension)
  if (media) return media
  if (extension === 'pdf') return 'pdf'
  if (/^(doc|docx|odt|rtf|txt|md|log)$/.test(extension)) return 'document'
  if (/^(csv|tsv|xls|xlsx|ods)$/.test(extension)) return 'spreadsheet'
  if (/^(zip|rar|7z|tar|gz|bz2|xz|tgz|tbz2|zst)$/.test(extension)) return 'archive'
  if (/^(js|jsx|mjs|tsx|html|css|json|xml|ya?ml|toml|sh|py|go|rs|java|sql)$/.test(extension)) return 'code'
  return 'other'
}

export function matchesFile(item: FileEntry, search: string, filter: FileFilter) {
  if (!item.name.toLocaleLowerCase().includes(search.trim().toLocaleLowerCase())) return false
  if (filter === 'all') return true
  // Keep folders navigable while filtering file types.
  if (item.directory) return true
  if (filter === 'folder') return false
  const extension = item.name.split('.').pop()?.toLowerCase() ?? ''
  return (mediaKind(extension) ?? 'other') === filter
}
export const isRestorePhoto = (path: string) => /\.(jpg|jpeg|png|webp)$/i.test(path)
