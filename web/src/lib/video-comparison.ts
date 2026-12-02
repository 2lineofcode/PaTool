export function comparisonDuration(source: number, result: number, start = 0, sample?: number) {
  if (![source, result, start].every(Number.isFinite) || source <= start || result <= 0 || start < 0) return 0
  if (sample !== undefined && (!Number.isFinite(sample) || sample <= 0)) return 0
  return Math.max(0, Math.min(source - start, result, sample ?? Infinity))
}
export function comparisonSeek(time: number, duration: number) {
  return Number.isFinite(time) ? Math.max(0, Math.min(time, duration)) : 0
}
