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
  const renderTiming = job => renderToStaticMarkup(createElement(JobTiming, { job }))
  const now = Date.now
  try {
    Date.now = () => 1796191262000
    const startedAt = 1796191200000
    assert.match(renderTiming({ status: 'running', startedAt }), /<dt>Durasi<\/dt><dd>1 mnt 2 dtk<\/dd>/)
    assert.match(renderTiming({ status: 'queued', startedAt }), /<dt>Durasi<\/dt><dd>—<\/dd>/)
    assert.match(renderTiming({ status: 'done', startedAt, durationMs: 60000 }), /<dt>Durasi<\/dt><dd>1 mnt 0 dtk<\/dd>/)
    assert.match(renderTiming({ status: 'processing' }), /<dt>Durasi<\/dt><dd>—<\/dd>/)
  } finally {
    Date.now = now
  }
  const { JobCardHeading } = await server.ssrLoadModule('/src/components/job-card-heading.tsx')
  const jobHeader = detail => renderToStaticMarkup(createElement(JobCardHeading, {
    input: 'media/clip.mkv', detail, icon: Video01Icon, status: 'done', statusLabel: 'Selesai',
  }))
  assert.match(jobHeader(['JA → EN + ID']), /data-variant="secondary"[^>]*>.*JA → EN \+ ID/)
  assert.equal((jobHeader(['GPU', 'AV1', 'CQ 30']).match(/data-variant="secondary"/g) ?? []).length, 3)
  assert.doesNotMatch(jobHeader(), /class="job-detail"/)
  const { HomeDashboard } = await server.ssrLoadModule('/src/components/home-dashboard.tsx')
  const dashboard = renderToStaticMarkup(createElement(HomeDashboard, {
    activity: { subtitle: { active: 5, running: 2, queued: 3 }, compress: { active: 4, running: 1, queued: 3 } },
    services: [{ id: 'browser', name: 'Chromium', online: true }, { id: 'restore', name: 'Restorasi wajah', online: false }],
    checkedAt: '2026-12-03T18:00:00Z', downloadsBytes: 1024, serviceError: false,
  }))
  assert.match(dashboard, /<dd><strong>3<\/strong><\/dd>/)
  assert.match(dashboard, /<dd><strong>6<\/strong><\/dd>/)
  assert.match(dashboard, /Job terbaru/)
  assert.match(dashboard, /1\/2 Online/)
  assert.match(dashboard, /href="https:\/\/github\.com\/jlesage\/docker-chromium" target="_blank" rel="noopener noreferrer"/)
  assert.match(dashboard, /href="https:\/\/github\.com\/sczhou\/CodeFormer" target="_blank" rel="noopener noreferrer" aria-label="Restorasi wajah di GitHub \(tab baru\)"/)
  assert.match(dashboard, /Downloads · 1\.0 KiB/)
  assert.doesNotMatch(dashboard, /Perbarui status layanan/)
  assert.match(dashboard, /class="app-icon" aria-hidden="true"/)

  const { HomeJobTrend } = await server.ssrLoadModule('/src/components/home-job-trend.tsx')
  const trend = Array.from({ length: 30 }, (_, index) => ({
    date: '2026-11-' + String(index + 1).padStart(2, '0'),
    completed: index === 29 ? 4 : 0,
    failed: index === 29 ? 2 : 0,
  }))
  const chart = renderToStaticMarkup(createElement(HomeJobTrend, {
    trend, downloadsTrend: [{ date: '2026-11-27', bytes: 1024 }, { date: '2026-11-30', bytes: 3072 }],
    downloadsBytes: 4096, unavailable: false,
  }))
  assert.equal((chart.match(/class="trend-day"/g) ?? []).length, 28)
  assert.equal((chart.match(/tabindex="0"/g) ?? []).length, 2)
  assert.match(chart, /aria-pressed="true">14 hari/)
  assert.match(chart, /4 selesai, 2 gagal/)
  assert.match(chart, /<strong>6<\/strong>/)
  assert.match(chart, /<strong>4\.0 KiB<\/strong>/)
  assert.match(chart, /3\.0 KiB · \+2\.0 KiB/)
  assert.match(chart, /belum tercatat/)
  assert.match(chart, /class="downloads-trend-line"/)
  console.log('Job and dashboard UI checks passed')
} finally {
  await server.close()
}
