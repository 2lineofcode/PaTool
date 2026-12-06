import { LoadingLines } from '@/components/ui/skeleton'
import { useEffect, useState } from 'react'
import { Button } from '@/components/ui/button'
import { MediaMetadata } from '@/components/media-metadata'
import { downloadBytes } from '@/lib/downloads'
import { isSubtitleMedia } from '@/lib/subtitle-jobs'

import { getJobFileInfo } from '@/lib/job-actions'
import type { FileInfoEntry } from '@/lib/job-actions'

export function FileInfo({ path }: { path: string }) {
  const [result, setResult] = useState<{ path: string; file?: FileInfoEntry; error?: string } | null>(null)
  const [reload, setReload] = useState(0)
  useEffect(() => {
    const controller = new AbortController()
    getJobFileInfo(path, controller.signal)
      .then(file => { if (!controller.signal.aborted) setResult({ path, file }) })
      .catch(error => { if (!controller.signal.aborted) setResult({ path, error: error.message }) })
    return () => controller.abort()
  }, [path, reload])
  if (!result || result.path !== path) return <LoadingLines label="Membaca info file…" className="rounded-md border p-3" />
  if (!result.file) return <div><p role="alert" className="destructive">{result.error}</p><Button variant="outline" size="sm" onClick={() => setReload(value => value + 1)}>Coba lagi</Button></div>
  const file = result.file
  return <>
    <dl className="media-metadata" aria-label="Info file">
      <div><dt>Nama</dt><dd>{file.name}</dd></div>
      <div><dt>Jenis</dt><dd>{file.name.split('.').pop()?.toUpperCase()}</dd></div>
      <div><dt>Ukuran</dt><dd>{downloadBytes(file.size)}</dd></div>
      <div><dt>Diubah</dt><dd>{new Date(file.modified).toLocaleString('id-ID')}</dd></div>
    </dl>
    {isSubtitleMedia(path) && <MediaMetadata path={path} />}
  </>
}
