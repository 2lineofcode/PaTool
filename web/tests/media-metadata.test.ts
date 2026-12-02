import assert from 'node:assert/strict'
import { mediaDuration, mediaBitrate } from '../src/lib/media-metadata.ts'
assert.equal(mediaDuration(3665.9), '01:01:05')
assert.equal(mediaDuration(0), '—')
assert.equal(mediaDuration(NaN), '—')
assert.equal(mediaDuration(90000), '25:00:00')
assert.equal(mediaBitrate(1234567), '1.23 Mbps')
assert.equal(mediaBitrate(96000), '96 kbps')
assert.equal(mediaBitrate(0), '—')
console.log('Metadata duration/bitrate formatting passed')
