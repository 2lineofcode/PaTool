export const pages = ['home', 'download', 'subtitle', 'kiyo', 'keep', 'compress', 'files', 'workflow', 'settings', 'log'] as const
export type Page = typeof pages[number]
export function parsePage(hash: string): Page {
  const value = hash.replace(/^#/, '')
  if (value.startsWith('log?')) return 'log'
  if (value === 'pipeline' || value.startsWith('pipeline?') || value.startsWith('workflow?')) return 'workflow'
  return pages.find(page => page === value) ?? 'home'
}

export function navigate(url: string | URL) {
  if (String(url) === location.href) return
  history.pushState(null, '', url)
  window.dispatchEvent(new PopStateEvent('popstate'))
}
