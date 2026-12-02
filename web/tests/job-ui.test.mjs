import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { createServer } from 'vite'
import { Video01Icon } from '@hugeicons/core-free-icons'

const server = await createServer({
  root: fileURLToPath(new URL('..', import.meta.url)),
  server: { middlewareMode: true, ws: false, host: '0.0.0.0' },
})
try {
  const { JobEmptyState } = await server.ssrLoadModule('/src/components/job-empty-state.tsx')
  const props = { loading: false, icon: Video01Icon, title: 'Belum ada proses', description: 'Pilih video untuk mulai.', pickerId: 'kiyo-file', label: 'Pilih video', disabled: false }
  const empty = renderToStaticMarkup(createElement(JobEmptyState, props))
  assert.match(empty, /Belum ada proses/)
  assert.match(empty, /Pilih video untuk mulai/)
  assert.match(empty, /<button/)
  const loading = renderToStaticMarkup(createElement(JobEmptyState, { ...props, loading: true }))
  assert.match(loading, /aria-busy="true"/)
  assert.match(loading, /Memuat riwayat/)
  assert.doesNotMatch(loading, /<button/)
  assert.match(renderToStaticMarkup(createElement(JobEmptyState, { ...props, disabled: true })), /disabled=""/)
  let clicked = ''
  globalThis.document = { getElementById: id => ({ click: () => { clicked = id } }) }
  JobEmptyState(props).props.children[2].props.onClick()
  assert.equal(clicked, 'kiyo-file')
  delete globalThis.document

  const { JobTiming } = await server.ssrLoadModule('/src/components/job-timing.tsx')
  const timing = renderToStaticMarkup(createElement(JobTiming, { job: { startedAt: 1796191200000, durationMs: 62000 } }))
  assert.match(timing, /1 mnt 2 dtk/)
  assert.match(timing, /<time dateTime=/)
  assert.match(timing, /<dt>Selesai<\/dt><dd>—<\/dd>/)
  console.log('Job loading, empty state, picker action, and timing checks passed')
} finally {
  await server.close()
}
