export const kiyoProgressLabels: Record<string, string> = {
  preparing: 'Persiapan model',
  detect: 'Deteksi',
  ltx: 'Restorasi LTX',
  remaster: 'Restorasi / encode',
  remux: 'Remux',
}
export function parseKiyoProgress(log: string) {
  // Kukkiri's percentages are already weighted across passes; keep the native values.
  const text = log.replace(/\x1b\[[0-?]*[ -/]*[@-~]/g, '')
  const pattern = /(?:^|[\r\n])[ \t]*(preparing|detect|ltx|remaster|remux):[ \t]*(\d{1,3}(?:\.\d+)?)[ \t]*%([^\r\n]*)/g
  let latest: { stage: string; label: string; percent: number; etaMinutes?: number; etaInPass: boolean; fps?: number } | undefined
  for (const match of text.matchAll(pattern)) {
    const percent = Number(match[2])
    if (percent > 100) continue
    const eta = /,\s*(\d+(?:\.\d+)?)\s+min left/.exec(match[3])
    const fps = /,\s*(\d+(?:\.\d+)?)\s+fps/.exec(match[3])
    latest = { stage: match[1], label: kiyoProgressLabels[match[1]], percent,
      etaMinutes: eta ? Number(eta[1]) : undefined, etaInPass: match[3].includes('in this pass'),
      fps: fps ? Number(fps[1]) : undefined }
  }
  return latest
}
