import assert from 'node:assert/strict'
import { downloadBytes } from '../src/lib/downloads.ts'
assert.equal(downloadBytes(0), '0 B')
assert.equal(downloadBytes(1024), '1.0 KiB')
assert.equal(downloadBytes(1024 ** 3 * 1.5), '1.5 GiB')
assert.equal(downloadBytes(-1), '—')
assert.equal(downloadBytes(Number.NaN), '—')
console.log('Download byte/speed formatting passed')
