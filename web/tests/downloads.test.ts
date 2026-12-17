import assert from 'node:assert/strict'
import { downloadBytes, fileTotalSize } from '../src/lib/downloads.ts'
assert.equal(downloadBytes(0), '0 B')
assert.equal(downloadBytes(1024), '1.0 KiB')
assert.equal(downloadBytes(1024 ** 3 * 1.5), '1.5 GiB')
assert.equal(downloadBytes(-1), '—')
assert.equal(downloadBytes(Number.NaN), '—')
assert.equal(fileTotalSize(28_300_000_000), '(28.3GB)')
assert.equal(fileTotalSize(0), '(0B)')
assert.equal(fileTotalSize(undefined), '—')
console.log('Download byte/speed formatting passed')
