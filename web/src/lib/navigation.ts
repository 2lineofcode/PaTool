export const pages = ['home', 'download', 'subtitle', 'kiyo', 'keep', 'compress', 'files', 'settings', 'log'] as const
export type Page = typeof pages[number]
export function parsePage(hash: string): Page {
  const value = hash.replace(/^#/, '')
  if (value.startsWith('log?')) return 'log'
  return pages.find(page => page === value) ?? 'home'
}

export function navigate(url: string | URL) {
  if (String(url) === location.href) return
  history.pushState(null, '', url)
  window.dispatchEvent(new PopStateEvent('popstate'))
}
