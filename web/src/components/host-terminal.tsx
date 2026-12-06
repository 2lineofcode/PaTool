import { LoadingSkeleton, Skeleton } from '@/components/ui/skeleton'
import { useEffect, useRef, useState } from 'react'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

export default function HostTerminal({ open }: { open: boolean }) {
  const area = useRef<HTMLDivElement>(null)
  const loginForm = useRef<HTMLFormElement>(null)
  const terminal = useRef<Terminal | null>(null)
  const socket = useRef<WebSocket | null>(null)
  const [available, setAvailable] = useState<boolean | null>(null)
  const [status, setStatus] = useState('')
  const [phase, setPhase] = useState<'idle' | 'connecting' | 'connected'>('idle')

  useEffect(() => {
    const term = new Terminal({
      disableStdin: true,
      fontSize: 14,
      theme: { background: '#111111', foreground: '#f5f5f5' },
    })
    const fit = new FitAddon()
    const element = area.current!
    term.loadAddon(fit)
    term.open(element)
    terminal.current = term
    const resize = new ResizeObserver(() => {
      if (element.clientWidth && element.clientHeight) fit.fit()
    })
    resize.observe(element)
    const input = term.onData(data => {
      const ws = socket.current
      if (ws?.readyState === WebSocket.OPEN) ws.send(new TextEncoder().encode(data))
    })
    const size = term.onResize(({ rows, cols }) => {
      const ws = socket.current
      if (!term.options.disableStdin && ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ rows, cols }))
    })
    return () => {
      const ws = socket.current
      socket.current = null
      ws?.close()
      resize.disconnect()
      input.dispose()
      size.dispose()
      terminal.current = null
      term.dispose()
    }
  }, [])

  useEffect(() => {
    if (!open) {
      loginForm.current?.reset()
      return
    }
    if (available !== null) return
    const controller = new AbortController()
    setStatus('')
    fetch('/api/terminal', { signal: controller.signal }).then(async response => {
      if (!response.ok) throw new Error()
      const { available } = await response.json() as { available: boolean }
      if (!controller.signal.aborted) {
        setAvailable(available)
        setStatus(available ? 'Siap dihubungkan.' : 'Buka PaTool lewat alamat Tailscale untuk memakai terminal.')
      }
    }).catch(() => {
      if (!controller.signal.aborted) setStatus('Akses terminal gagal diperiksa. Buka ulang panel.')
    })
    return () => controller.abort()
  }, [open, available])

  useEffect(() => {
    if (open && phase === 'connected') terminal.current?.focus()
  }, [open, phase])

  return <>
    <div className="flex items-center justify-between gap-3">
      {status ? <p className="text-sm text-muted-foreground" role="status">{status}</p>
        : <LoadingSkeleton label="Memeriksa akses terminal…"><Skeleton className="h-3 w-40" /></LoadingSkeleton>}
      {phase !== 'idle' && <Button variant="outline" onClick={() => socket.current?.close()}>Putuskan</Button>}
    </div>
    <div className="min-h-0 flex-1 overflow-hidden rounded-md bg-[#111111] p-3">
      <div className="h-full" aria-label="Terminal SSH" ref={area} />
    </div>
    {available && phase === 'idle' && <form ref={loginForm} className="flex items-end gap-2" onSubmit={event => {
      event.preventDefault()
      const term = terminal.current
      if (!term || socket.current) return
      const form = event.currentTarget
      let password = String(new FormData(form).get('password') ?? '')
      form.reset()
      term.reset()
      const url = new URL('/api/terminal/connect', location.href)
      url.protocol = location.protocol === 'https:' ? 'wss:' : 'ws:'
      const ws = new WebSocket(url)
      socket.current = ws
      ws.binaryType = 'arraybuffer'
      setPhase('connecting')
      setStatus('Menghubungkan ke SSH…')
      let serverError = ''
      ws.onopen = () => {
        if (socket.current === ws) ws.send(JSON.stringify({ password, rows: term.rows, cols: term.cols }))
        password = ''
      }
      ws.onmessage = event => {
        if (socket.current !== ws) return
        if (event.data instanceof ArrayBuffer) {
          term.write(new Uint8Array(event.data))
        } else if (event.data === 'connected') {
          setPhase('connected')
          setStatus('SSH terhubung.')
          term.options.disableStdin = false
          ws.send(JSON.stringify({ rows: term.rows, cols: term.cols }))
        } else {
          serverError = event.data
          setStatus(serverError)
        }
      }
      ws.onerror = () => {
        serverError = 'Koneksi terminal gagal.'
      }
      ws.onclose = () => {
        password = ''
        if (socket.current !== ws) return
        socket.current = null
        term.options.disableStdin = true
        setPhase('idle')
        setStatus(serverError || 'Sesi SSH berakhir.')
      }
    }}>
      <label className="min-w-0 flex-1 text-sm" htmlFor="terminal-password">
        Kata sandi SSH
        <Input className="mt-1" id="terminal-password" name="password" type="password" autoComplete="off" required maxLength={1024} />
      </label>
      <Button type="submit">Hubungkan</Button>
    </form>}
  </>
}
