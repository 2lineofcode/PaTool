import assert from 'node:assert/strict'
import { subtitleToVtt, videoType } from '../src/lib/subtitles.ts'
const converted = subtitleToVtt('\uFEFF1\r\n00:00:01,250 --> 00:00:03,500\r\nHalo\r\nDunia\r\n\r\n2\r\n00:01:00,000 --> 00:01:02,000\r\nTest\r\n')
assert(converted.startsWith('WEBVTT\n\n1\n00:00:01.250 --> 00:00:03.500'))
assert(converted.includes('Halo\nDunia'))
assert.equal((converted.match(/ --> /g) ?? []).length, 2)
assert.equal(subtitleToVtt('WEBVTT\n\n00:00.000 --> 00:01.000\nVTT'), 'WEBVTT\n\n00:00.000 --> 00:01.000\nVTT\n')
for (const invalid of ['', 'not subtitles', '1\n00:00:03,000 --> 00:00:01,000\nNo', '1\n00:99:00,000 --> 00:00:01,000\nNo']) assert.throws(() => subtitleToVtt(invalid))
assert.equal(videoType('VIDEO.MP4'), 'video/mp4')
assert.equal(videoType('file.html'), undefined)
console.log('SRT/VTT conversion, timestamps, and video format checks passed')

const { parseSubtitleCues } = await import('../src/lib/subtitles.ts')
assert.deepEqual(parseSubtitleCues('\uFEFF7\r\n00:00:01,250 --> 00:00:03,500\r\nHalo 日本語\r\nDunia'), [{ number: '7', start: '00:00:01,250', end: '00:00:03,500', text: 'Halo 日本語\nDunia' }])
assert.equal(parseSubtitleCues('WEBVTT\n\nNOTE ignored\ncomment\n\nid\n00:01.000 --> 00:02.000 align:start\n<b>Halo</b>')[0].text, '<b>Halo</b>')
assert.equal(parseSubtitleCues(converted).length, 2)
for (const invalid of ['WEBVTT', 'WEBVTT\n\n00:02.000 --> 00:01.000\nNo', 'WEBVTT\n\ninvalid']) assert.throws(() => parseSubtitleCues(invalid))
console.log('Subtitle viewer parsing checks passed')
