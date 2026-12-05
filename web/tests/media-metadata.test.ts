import assert from 'node:assert/strict'
import { mediaDuration, mediaBitrate, videoSummary } from '../src/lib/media-metadata.ts'
assert.equal(mediaDuration(3665.9), '01:01:05')
assert.equal(mediaDuration(0), '—')
assert.equal(mediaDuration(NaN), '—')
assert.equal(mediaDuration(90000), '25:00:00')
assert.equal(mediaBitrate(1234567), '1.23 Mbps')
assert.equal(mediaBitrate(96000), '96 kbps')
assert.equal(mediaBitrate(0), '—')
const metadata = { size: 1000, duration: 1, bitRate: 2400000, format: 'matroska', audio: [], subtitles: [] }
assert.deepEqual(videoSummary({ ...metadata, video: { codec: 'hevc', width: 1920, height: 1080, fps: 24, pixelFormat: 'yuv420p' } }), ['1920 × 1080', 'HEVC', '2.40 Mbps'])
assert.deepEqual(videoSummary({ ...metadata, bitRate: 0 }), ['—', '—', '—'])
console.log('Metadata formatting passed')
