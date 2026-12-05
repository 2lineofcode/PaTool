import { HugeiconsIcon } from '@hugeicons/react'
import { ComputerIcon, Moon02Icon, Sun03Icon } from '@hugeicons/core-free-icons'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { parseTheme } from '@/lib/theme'
import type { Theme } from '@/lib/theme'
import { useTheme } from '@/lib/use-theme'

export function ThemeMenuItems({ theme, onThemeChange }: { theme: Theme; onThemeChange: (theme: Theme) => void }) {
  return <DropdownMenuRadioGroup value={theme} onValueChange={value => onThemeChange(parseTheme(value))}>
    <DropdownMenuRadioItem value="system"><HugeiconsIcon icon={ComputerIcon} size={16} aria-hidden="true" />System</DropdownMenuRadioItem>
    <DropdownMenuRadioItem value="light"><HugeiconsIcon icon={Sun03Icon} size={16} aria-hidden="true" />Light</DropdownMenuRadioItem>
    <DropdownMenuRadioItem value="dark"><HugeiconsIcon icon={Moon02Icon} size={16} aria-hidden="true" />Dark</DropdownMenuRadioItem>
  </DropdownMenuRadioGroup>
}

export function ThemeSwitch() {
  const [theme, setTheme] = useTheme()
  const Icon = theme === 'system' ? ComputerIcon : theme === 'dark' ? Moon02Icon : Sun03Icon
  return <DropdownMenu>
    <DropdownMenuTrigger asChild><Button variant="ghost" size="icon" aria-label="Pilih tema" title="Pilih tema"><HugeiconsIcon icon={Icon} size={18} aria-hidden="true" /></Button></DropdownMenuTrigger>
    <DropdownMenuContent align="end">
      <ThemeMenuItems theme={theme} onThemeChange={setTheme} />
    </DropdownMenuContent>
  </DropdownMenu>
}
