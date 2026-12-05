import assert from 'node:assert/strict'
import { fileKind, fileShortcut, matchesFile, parseFileView, pathsToMove, selectFiles, topLevelPaths, trashFolderContents } from '../src/lib/file-selection.ts'
assert.equal(parseFileView('bad'), 'list')
assert.equal(parseFileView('tree'), 'tree')
assert.deepEqual(selectFiles(['a'], 'b', ['a','b','c'], 'a', false, false), ['b'])
assert.deepEqual(selectFiles(['a'], 'b', ['a','b','c'], 'a', true, false), ['a','b'])
assert.deepEqual(selectFiles(['a','b'], 'b', ['a','b','c'], 'a', true, false), ['a'])
assert.deepEqual(selectFiles([], 'c', ['a','b','c'], 'a', false, true), ['a','b','c'])
assert.deepEqual(topLevelPaths(['folder/file','folder','other','folder']), ['folder','other'])
const trashed = ['FNS/clip.mp4', 'FNS/sub/track.srt', 'FNS', 'FNS2/clip.mp4'].map((path, id) => ({ path, id }))
assert.deepEqual(trashFolderContents(trashed, '', ''), {
  folders: [{ name: 'FNS', count: 2, path: 'FNS' }, { name: 'FNS2', count: 1, path: 'FNS2' }],
  entries: [trashed[2]],
})
assert.deepEqual(trashFolderContents(trashed, 'FNS', ''), {
  folders: [{ name: 'sub', count: 1, path: 'FNS/sub' }],
  entries: [trashed[0]],
})
assert.deepEqual(trashFolderContents(trashed, 'FNS', ' CLIP.MP4 '), {
  folders: [],
  entries: [trashed[0], trashed[3]],
})
assert.deepEqual(pathsToMove(['folder', 'one.txt'], 'folder/nested'), [])
assert.deepEqual(pathsToMove(['folder'], 'folder'), [])
assert.deepEqual(pathsToMove(['file.txt', 'folder/child.txt'], ''), ['folder/child.txt'])
assert.deepEqual(pathsToMove(['folder/one.txt', 'two.txt'], 'folder'), ['two.txt'])
console.log('Selection, range, view, and ancestor checks passed')

assert.equal(matchesFile({name: 'Movie.MP4', directory: false}, ' MOVIE ', 'video'), true)
assert.equal(matchesFile({name: 'Movie.MP4', directory: false}, '', 'audio'), false)
assert.equal(matchesFile({name: 'music.flac', directory: false}, '', 'audio'), true)
assert.equal(matchesFile({name: 'jp.srt', directory: false}, '', 'subtitle'), true)
assert.equal(matchesFile({name: 'photo.HEIC', directory: false}, '', 'image'), true)
assert.equal(matchesFile({name: 'notes.txt', directory: false}, '', 'other'), true)
assert.equal(matchesFile({name: 'notes.txt', directory: false}, '', 'folder'), false)
assert.equal(matchesFile({name: 'Videos', directory: true}, '', 'audio'), true)
assert.equal(matchesFile({name: 'Videos', directory: true}, 'absent', 'all'), false)
console.log('Name search and file type filters passed')

assert.equal(fileKind({ name: 'Movie.MP4', directory: true }), 'folder')
for (const [name, kind] of Object.entries({
  'Movie.MP4': 'video',
  'music.flac': 'audio',
  'captions.srt': 'subtitle',
  'photo.HEIC': 'image',
  'manual.PDF': 'pdf',
  'notes.docx': 'document',
  'budget.xlsx': 'spreadsheet',
  'backup.tar.gz': 'archive',
  'app.tsx': 'code',
  'README': 'other',
  'mp4': 'other',
})) {
  assert.equal(fileKind({ name, directory: false }), kind, name)
}
console.log('File icon types passed')

const shortcut = (key: string, modifiers: Partial<Parameters<typeof fileShortcut>[0]> = {}) =>
  fileShortcut({ key, metaKey: false, ctrlKey: false, altKey: false, shiftKey: false, repeat: false, isComposing: false, ...modifiers })
assert.equal(shortcut('i'), 'info')
assert.equal(shortcut('R'), 'rename')
assert.equal(shortcut('d'), 'download')
assert.equal(shortcut('Delete', { metaKey: true }), 'delete')
assert.equal(shortcut('Backspace', { metaKey: true }), 'delete')
assert.equal(shortcut('c', { metaKey: true }), 'preview')
assert.equal(shortcut('c'), undefined)
assert.equal(shortcut('c', { ctrlKey: true }), undefined)
assert.equal(shortcut('r', { metaKey: true }), undefined)
assert.equal(shortcut('d', { altKey: true }), undefined)
assert.equal(shortcut('i', { shiftKey: true }), undefined)
assert.equal(shortcut('r', { isComposing: true }), undefined)
assert.equal(shortcut('c', { metaKey: true, repeat: true }), undefined)
console.log('File keyboard shortcuts passed')
