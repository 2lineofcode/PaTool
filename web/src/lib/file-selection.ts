export type FileView = 'tree' | 'grid' | 'list' | 'columns'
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

export function pathsToMove(paths: string[], folder: string) {
  if (paths.some(path => folder === path || folder.startsWith(path + '/'))) return []
  return paths.filter(path => path.slice(0, Math.max(0, path.lastIndexOf('/'))) !== folder)
}

export type FileFilter = 'all' | 'video' | 'audio' | 'subtitle' | 'image' | 'folder' | 'other'
export function matchesFile(item: { name: string; directory: boolean }, search: string, filter: FileFilter) {
  if (!item.name.toLocaleLowerCase().includes(search.trim().toLocaleLowerCase())) return false
  if (filter === 'all') return true
  // Keep folders navigable while filtering file types.
  if (item.directory) return true
  if (filter === 'folder') return false
  const extension = item.name.split('.').pop()?.toLowerCase() ?? ''
  const kind = /^(mp4|mkv|mov|webm|m4v|avi|ts|mpg|mpeg|ogv)$/.test(extension) ? 'video'
    : /^(mp3|wav|flac|m4a|aac|ogg|opus|aiff)$/.test(extension) ? 'audio'
    : /^(srt|vtt|ass|ssa|sub)$/.test(extension) ? 'subtitle'
    : /^(jpg|jpeg|png|gif|webp|avif|svg|bmp|tif|tiff|heic)$/.test(extension) ? 'image' : 'other'
  return kind === filter
}
