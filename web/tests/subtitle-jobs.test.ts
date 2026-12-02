import assert from 'node:assert/strict'
import { isSubtitleMedia } from '../src/lib/subtitle-jobs.ts'
for (const name of ['VIDEO.MP4', '音声.flac', 'voice.m4a', 'movie.mkv', 'audio.OPUS']) assert(isSubtitleMedia(name))
for (const name of ['subtitle.srt', 'file.txt', 'movie.mp4.exe', 'http://example.invalid/']) assert(!isSubtitleMedia(name))
console.log('Whisper media selection checks passed')
