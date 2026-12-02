import { useEffect, useState } from 'react'
import { HugeiconsIcon } from '@hugeicons/react'
import { ComputerIcon, Moon02Icon, Sun03Icon } from '@hugeicons/core-free-icons'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { parseTheme, resolveTheme } from '@/lib/theme'
import type { Theme } from '@/lib/theme'

export function ThemeSwitch({ showLabel = false }: { showLabel?: boolean }) {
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
  const Icon = theme === 'system' ? ComputerIcon : theme === 'dark' ? Moon02Icon : Sun03Icon
  return <DropdownMenu>
    <DropdownMenuTrigger asChild><Button variant={showLabel ? "outline" : "ghost"} size={showLabel ? "default" : "icon"} aria-label="Pilih tema" title="Pilih tema"><HugeiconsIcon icon={Icon} size={18} />{showLabel && (theme === 'system' ? 'System' : theme === 'dark' ? 'Dark' : 'Light')}</Button></DropdownMenuTrigger>
    <DropdownMenuContent align="end">
      <DropdownMenuRadioGroup value={theme} onValueChange={value => setTheme(parseTheme(value))}>
        <DropdownMenuRadioItem value="system"><HugeiconsIcon icon={ComputerIcon} size={16} />System</DropdownMenuRadioItem>
        <DropdownMenuRadioItem value="dark"><HugeiconsIcon icon={Moon02Icon} size={16} />Dark</DropdownMenuRadioItem>
        <DropdownMenuRadioItem value="light"><HugeiconsIcon icon={Sun03Icon} size={16} />Light</DropdownMenuRadioItem>
      </DropdownMenuRadioGroup>
    </DropdownMenuContent>
  </DropdownMenu>
}
