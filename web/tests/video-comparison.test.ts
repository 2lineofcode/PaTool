import assert from 'node:assert/strict'
import { comparisonDuration, comparisonSeek } from '../src/lib/video-comparison.ts'
assert.equal(comparisonDuration(3600, 60, 120, 60), 60)
assert.equal(comparisonDuration(125, 60, 120, 60), 5)
assert.equal(comparisonDuration(65, 60, 0, 30), 30)
assert.equal(comparisonDuration(120, 119.9), 119.9)
for (const values of [[0,60], [60,0], [60,60,60], [60,60,-1], [Infinity,60], [60,60,0,0], [60,60,0,NaN]]) assert.equal(comparisonDuration(values[0], values[1], values[2], values[3]), 0)
assert.equal(comparisonSeek(-5, 60), 0)
assert.equal(comparisonSeek(75, 60), 60)
assert.equal(comparisonSeek(12.5, 60), 12.5)
assert.equal(comparisonSeek(NaN, 60), 0)
console.log('Comparison clip window, offsets, bounds and seeks passed')
