import { useEffect, useState } from 'react'
import { parseTheme, resolveTheme } from '@/lib/theme'
import type { Theme } from '@/lib/theme'

export function useTheme() {
  const [theme, setTheme] = useState<Theme>(() => {
    try { return parseTheme(localStorage.getItem('patool-theme')) } catch { return 'system' }
  })
  useEffect(() => {
    const media = matchMedia('(prefers-color-scheme: dark)')
    const apply = () => {
      const resolved = resolveTheme(theme, media.matches)
      document.documentElement.classList.toggle('dark', resolved === 'dark')
      document.documentElement.style.colorScheme = resolved
    }
    apply()
    try { localStorage.setItem('patool-theme', theme) } catch { /* Private storage may be unavailable. */ }
    media.addEventListener('change', apply)
    return () => media.removeEventListener('change', apply)
  }, [theme])
  return [theme, setTheme] as const
}
