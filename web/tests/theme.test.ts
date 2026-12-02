import assert from 'node:assert/strict'
import { parseTheme, resolveTheme } from '../src/lib/theme.ts'
assert.equal(parseTheme(null), 'system')
assert.equal(parseTheme('invalid'), 'system')
for (const theme of ['light', 'dark'] as const) {
  assert.equal(parseTheme(theme), theme)
  assert.equal(resolveTheme(theme, true), theme)
  assert.equal(resolveTheme(theme, false), theme)
}
assert.equal(resolveTheme('system', true), 'dark')
assert.equal(resolveTheme('system', false), 'light')
console.log('Theme preference and system resolution checks passed')
