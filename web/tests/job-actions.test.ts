import assert from 'node:assert/strict'
import { deleteJobFile, jobFileURL, getJobFileInfo, createOutputJob } from '../src/lib/job-actions.ts'

for (const file of ['video.mp4', 'folder a/hasil #1 & 日本.srt']) {
  const url = new URL(jobFileURL(file, 'http://192.168.10.97:8080/?media=old&video=old#subtitle'))
  assert.equal(url.hash, '#files')
  assert.equal(url.searchParams.get('select'), file)
  assert.equal(url.searchParams.get('folder'), file.split('/').slice(0, -1).join('/'))
  assert.equal(url.searchParams.has('media'), false)
  assert.equal(url.searchParams.has('video'), false)
}

const originalFetch = globalThis.fetch
try {
  const output = 'folder/result.srt'
  let result = { completed: [output], failed: {} as Record<string, string> }
  let status = 200
  globalThis.fetch = async (url, init) => {
    assert.equal(url, '/api/files/action')
    assert.equal(init?.method, 'POST')
    assert.deepEqual(JSON.parse(String(init?.body)), { action: 'delete', paths: [output] })
    return new Response(JSON.stringify(result), { status })
  }
  await deleteJobFile(output)
  result = { completed: [], failed: { [output]: 'Tidak diizinkan' } }
  await assert.rejects(deleteJobFile(output), /Tidak diizinkan/)
  result = { completed: [], failed: {} }
  await assert.rejects(deleteJobFile(output), /File gagal dihapus/)
  status = 403
  await assert.rejects(deleteJobFile(output), /File gagal dihapus/)
} finally {
  globalThis.fetch = originalFetch
}
console.log('Job file links, exact output deletion, and failure handling checks passed')

const fileInfoFetch = globalThis.fetch
try {
  const file = { name: 'hasil #1.srt', size: 1024, modified: '2026-12-02T01:00:00Z' }
  const signal = new AbortController().signal
  globalThis.fetch = async (url, init) => {
    assert.equal(new URL(String(url), 'http://test').searchParams.get('path'), 'folder a')
    assert.equal(init?.signal, signal)
    return Response.json([file])
  }
  assert.deepEqual(await getJobFileInfo('folder a/hasil #1.srt', signal), file)
  await assert.rejects(getJobFileInfo('folder a/missing.srt', signal), /File tidak ditemukan/)
  globalThis.fetch = async () => new Response('', { status: 403 })
  await assert.rejects(getJobFileInfo('root.srt'), /Info file tidak tersedia/)
} finally {
  globalThis.fetch = fileInfoFetch
}
console.log('File info metadata lookup and unavailable file checks passed')

const conflictFetch = globalThis.fetch
try {
  for (const choice of ['new', 'overwrite', null] as const) {
    const policies: string[] = []
    globalThis.fetch = async (_url, init) => {
      const body = JSON.parse(String(init?.body))
      assert.equal(body.path, 'source.mp4')
      policies.push(body.outputPolicy)
      return policies.length === 1
        ? Response.json({ code: 'output_exists', path: 'source-compress-gpu-av1.mp4', canOverwrite: true }, { status: 409 })
        : Response.json({ id: 'created' })
    }
    const result = await createOutputJob('/api/compress', { path: 'source.mp4' }, async conflict => {
      assert.equal(conflict.path, 'source-compress-gpu-av1.mp4')
      assert.equal(conflict.canOverwrite, true)
      return choice
    })
    assert.deepEqual(policies, choice ? ['ask', choice] : ['ask'])
    assert.deepEqual(result, choice ? { id: 'created' } : null)
  }
  globalThis.fetch = async () => new Response('Masih ada job aktif', { status: 409 })
  await assert.rejects(createOutputJob('/api/kiyo', {}, async () => { throw new Error('Unexpected prompt') }), /Masih ada job aktif/)
} finally { globalThis.fetch = conflictFetch }
console.log('Conflict choices, cancellation, and non-filename errors passed')
