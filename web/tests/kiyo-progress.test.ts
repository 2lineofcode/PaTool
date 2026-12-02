import assert from 'node:assert/strict'
import { parseKiyoProgress } from '../src/lib/kiyo-progress.ts'
assert.equal(parseKiyoProgress('model loading\nCUDA: warning 95%'), undefined)
assert.equal(parseKiyoProgress('check: mosaic on 32.5% of keyframes'), undefined)
assert.equal(parseKiyoProgress('preparing:   0.0%   ')?.percent, 0)
assert.deepEqual(parseKiyoProgress('\rpreparing: 0.0%\rdetect: 0.9%, 18.2 min left in this pass   '), {
  stage: 'detect', label: 'Deteksi', percent: 0.9, etaMinutes: 18.2, etaInPass: true, fps: undefined,
})
assert.equal(parseKiyoProgress('detect: 15.0%\npreparing: 15.0%\nltx: 50.0%')?.percent, 50)
assert.equal(parseKiyoProgress('ltx: 85.0%\npreparing: 85.0%')?.stage, 'preparing')
assert.deepEqual(parseKiyoProgress('warning\n\x1b[32mremaster: 89.2%, 2.4 min left, 31 fps\x1b[0m\n[WARN] noisy message 80%'), {
  stage: 'remaster', label: 'Restorasi / encode', percent: 89.2, etaMinutes: 2.4, etaInPass: false, fps: 31,
})
assert.equal(parseKiyoProgress('remux: 99.0%\rremux: 100.0%')?.percent, 100)
assert.equal(parseKiyoProgress('remaster: 101.0%'), undefined)
assert.equal(parseKiyoProgress('ltx: 34.'), undefined)
assert.equal(parseKiyoProgress('remaster: 22.1%\nremux: 99.0%, 0.1 min left')?.stage, 'remux')
console.log('Kiyo native stages, percentages, ETA, FPS, CR/ANSI and warning filtering passed')
