import { Input } from '@/components/ui/input'
import { compressionBytesPerHour } from '@/lib/compression'
import type { CompressionOptions } from '@/lib/compression'
import { downloadBytes } from '@/lib/downloads'

export function CompressionFields({ options, disabled, onChange }: {
  options: CompressionOptions
  disabled: boolean
  onChange: (options: CompressionOptions) => void
}) {
  const change = (patch: Partial<CompressionOptions>) => onChange({ ...options, ...patch })
  const cpu = options.engine === 'cpu'
  const qualityLabel = cpu ? 'CRF' : 'CQ'
  const target = options.targetSizeMB
  const mode = options.mode || 'quality'
  return <>
    <label>Engine<select value={options.engine ?? 'gpu'} disabled={disabled} onChange={event => {
      const engine = event.target.value
      change({ engine, codec: engine === 'cpu' ? 'hevc' : options.codec })
    }}>
      <option value="gpu">GPU · NVIDIA NVENC</option><option value="cpu">CPU · x265 Medium</option>
    </select></label>
    <div className="compress-options-grid">
      <label>Codec<select value={options.codec} disabled={disabled} onChange={event => change({ codec: event.target.value })}>
        <option value="h264" disabled={cpu}>H.264</option><option value="hevc">H.265</option><option value="av1" disabled={cpu}>AV1</option>
      </select></label>
      <label>Container<select value={options.container ?? 'mp4'} disabled={disabled} onChange={event => change({ container: event.target.value === 'mkv' ? 'mkv' : 'mp4' })}>
        <option value="mp4">MP4</option><option value="mkv">MKV</option>
      </select></label>
    </div>
    <div className="compress-options-grid">
      <label>Mode<select value={target !== undefined ? 'target' : mode} disabled={disabled} onChange={event => {
        const next = event.target.value
        change({
          mode: next === 'target' ? 'bitrate' : next,
          targetSizeMB: next === 'target' ? 500 : undefined,
          audioBitrate: next === 'target' && options.audioBitrate === -2 ? 128 : options.audioBitrate,
        })
      }}>
        <option value="target">Target ukuran</option><option value="bitrate">Bitrate</option><option value="quality">Kualitas {qualityLabel}</option>
      </select></label>
      {target !== undefined ? <label>Target video penuh · MB
        <Input type="number" min={1} max={100000} step={1} required value={target < 0 ? '' : target} disabled={disabled}
          onChange={event => change({ targetSizeMB: Number(event.target.value) || -1 })} />
      </label> : mode === 'quality' ? <label>{qualityLabel} · 18–40
        <Input type="number" min={18} max={40} required value={options.quality} disabled={disabled}
          onChange={event => change({ quality: Number(event.target.value) })} />
      </label> : <label>Bitrate video · kbps
        <Input type="number" min={200} max={50000} step={1} required value={options.videoBitrate} disabled={disabled}
          onChange={event => change({ videoBitrate: Number(event.target.value) })} />
      </label>}
    </div>
    <div className="compress-options-grid">
      <label>Resolusi maks.<select value={options.resolution || 'original'} disabled={disabled} onChange={event => change({ resolution: event.target.value })}>
        <option value="original">Asli</option><option value="1080">1920 × 1080</option><option value="720">1280 × 720</option><option value="480">854 × 480</option>
      </select></label>
      <label>FPS maks.<select value={options.fps} disabled={disabled} onChange={event => change({ fps: Number(event.target.value) })}>
        <option value={0}>Asli</option><option value={24}>24</option><option value={30}>30</option><option value={60}>60</option>
      </select></label>
    </div>
    <label>Audio · trek pertama<select value={options.audioBitrate || 128} disabled={disabled} onChange={event => change({ audioBitrate: Number(event.target.value) })}>
      {[64, 96, 128, 160, 192].map(rate => <option key={rate} value={rate}>{rate} kbps</option>)}
      <option value={-2} disabled={target !== undefined}>Asli · copy</option><option value={-1}>Tanpa audio</option>
    </select></label>
    <p className="compress-hint">{target !== undefined ? 'Bitrate dihitung dari durasi video penuh dengan margin 5%. Ukuran akhir bisa berbeda.'
      : mode === 'bitrate' ? `≈ ${downloadBytes(compressionBytesPerHour(options))}/jam. Ukuran akhir bisa berbeda.${options.audioBitrate === -2 ? ' Audio copy belum termasuk estimasi.' : ''}`
        : `${qualityLabel} lebih tinggi menghasilkan file lebih kecil dengan detail yang berkurang.`}</p>
  </>
}
