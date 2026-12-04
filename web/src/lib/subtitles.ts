export function subtitleToVtt(source: string): string {
  const text = source.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n').trim()
  if (/^WEBVTT(?:\s|$)/.test(text)) return text + '\n'
  const time = '(\\d{2,}):([0-5]\\d):([0-5]\\d)[,.](\\d{3})'
  const timing = new RegExp(`^${time}\\s+-->\\s+${time}(?:[ \\t]+.*)?$`)
  const blocks = text.split(/\n[ \t]*\n/)
  if (!text) throw new Error('Subtitle kosong.')
  const cues = blocks.map(block => {
    const lines = block.split('\n')
    const index = /^\d+$/.test(lines[0]) ? 1 : 0
    const match = timing.exec(lines[index] ?? '')
    if (!match || lines.length <= index + 1) throw new Error('Format SRT tidak valid.')
    const start = Number(match[1]) * 3600000 + Number(match[2]) * 60000 + Number(match[3]) * 1000 + Number(match[4])
    const end = Number(match[5]) * 3600000 + Number(match[6]) * 60000 + Number(match[7]) * 1000 + Number(match[8])
    if (end < start) throw new Error('Timestamp subtitle tidak valid.')
    lines[index] = `${match[1]}:${match[2]}:${match[3]}.${match[4]} --> ${match[5]}:${match[6]}:${match[7]}.${match[8]}`
    return lines.join('\n')
  })
  return `WEBVTT\n\n${cues.join('\n\n')}\n`
}
export function videoType(name: string): string | undefined {
  const dot = name.lastIndexOf('.')
  if (dot < 0) return undefined
  return ({ '.mp4': 'video/mp4', '.m4v': 'video/mp4', '.mkv': 'video/matroska', '.webm': 'video/webm', '.mov': 'video/quicktime', '.ogv': 'video/ogg' } as Record<string, string>)[name.slice(dot).toLowerCase()]
}

export function parseSubtitleCues(source: string) {
  const vtt = subtitleToVtt(source)
  const time = '(?:([0-9]{2,}):)?([0-5][0-9]):([0-5][0-9])\\.([0-9]{3})'
  const timing = new RegExp(`^${time} --> ${time}(?:[ \\t]+.*)?$`)
  const cues = []
  for (const block of vtt.split(/\n[ \t]*\n/).slice(1)) {
    const lines = block.trim().split('\n')
    if (!lines[0] || /^(NOTE(?:\s|$)|STYLE$|REGION$)/.test(lines[0])) continue
    const index = lines[0].includes('-->') ? 0 : 1
    const match = timing.exec(lines[index] ?? '')
    if (!match || lines.length <= index + 1) throw new Error('Format subtitle tidak valid.')
    const milliseconds = (offset: number) => Number(match[offset] ?? 0) * 3600000 + Number(match[offset + 1]) * 60000 + Number(match[offset + 2]) * 1000 + Number(match[offset + 3])
    if (milliseconds(5) < milliseconds(1)) throw new Error('Timestamp subtitle tidak valid.')
    const stamp = (offset: number) => `${match[offset] ?? '00'}:${match[offset + 1]}:${match[offset + 2]},${match[offset + 3]}`
    cues.push({ number: index ? lines[0] : String(cues.length + 1), start: stamp(1), end: stamp(5), text: lines.slice(index + 1).join('\n') })
  }
  if (!cues.length) throw new Error('Subtitle kosong.')
  return cues
}
