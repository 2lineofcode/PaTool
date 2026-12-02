import assert from 'node:assert/strict'
import { builtinCompressionPresets, compressionBytesPerHour, sampleFullSize } from '../src/lib/compression.ts'
const small = builtinCompressionPresets.find(p => p.id === 'small720')!.options
assert.equal(compressionBytesPerHour(small), 583200000)
assert.equal(compressionBytesPerHour({ ...small, audioBitrate: -1 }), 540000000)
assert.equal(small.mode, 'bitrate')
assert.equal(builtinCompressionPresets.find(p => p.id === 'balanced')!.options.mode, 'quality')


assert.equal(sampleFullSize(1000, 60, 3600), 60000)
assert.equal(sampleFullSize(1000, 30, 30), 1000)
assert.equal(sampleFullSize(1000, 0, 30), 0)

console.log('Compression preset and sample size estimates passed')

const cpu = builtinCompressionPresets.find(p => p.id === 'cpu-x265')!.options
assert.equal(cpu.engine, 'cpu')
assert.equal(cpu.codec, 'hevc')
assert.equal(cpu.mode, 'quality')
assert.equal(cpu.quality, 26)
assert.equal(cpu.audioBitrate, -2)
assert.equal(cpu.resolution, 'original')
assert.equal(cpu.fps, 0)
