import { useState } from 'react'

export function useStoredPreference<T>(key: string, fallback: T, parse?: (value: unknown) => T) {
  const [value, setValue] = useState(() => {
    try {
      const saved = localStorage.getItem(key)
      if (saved === null) return fallback
      const decoded: unknown = JSON.parse(saved)
      if (parse) return parse(decoded)
      return decoded !== null && typeof decoded === typeof fallback ? decoded as T : fallback
    } catch {
      return fallback
    }
  })

  function update(next: T) {
    setValue(next)
    try { localStorage.setItem(key, JSON.stringify(next)) } catch { /* Storage may be unavailable. */ }
  }

  return [value, update] as const
}
