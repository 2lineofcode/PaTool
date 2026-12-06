import assert from 'node:assert/strict'
import { pages, parsePage } from '../src/lib/navigation.ts'
for (const page of pages) assert.equal(parsePage('#' + page), page)
assert.equal(parsePage('#pipeline'), 'workflow')
assert.equal(parsePage('#pipeline?id=example'), 'workflow')
assert.equal(parsePage('#workflow?id=example'), 'workflow')
assert.equal(parsePage('#settings'), 'settings')
assert.equal(parsePage(''), 'home')
assert.equal(parsePage('#unknown'), 'home')
console.log('Navigation checks passed')
