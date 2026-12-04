import { useEffect, useRef } from 'react'

export function DownloadsTrendLine({ values, max }: { values: (number | null)[]; max: number }) {
  const canvasRef = useRef<HTMLCanvasElement>(null)

  useEffect(() => {
    const canvas = canvasRef.current
    const context = canvas?.getContext('2d')
    if (!canvas || !context) return

    function draw() {
      if (!canvas || !context) return
      const { clientWidth: width, clientHeight: height } = canvas
      if (!width || !height) return
      const scale = window.devicePixelRatio || 1
      canvas.width = Math.round(width * scale)
      canvas.height = Math.round(height * scale)
      context.setTransform(scale, 0, 0, scale, 0, 0)
      context.fillStyle = context.strokeStyle = getComputedStyle(canvas).color
      context.lineWidth = 2
      context.lineCap = 'round'

      const points = values.map((value, index) => value === null ? null : {
        x: (index + .5) * width / values.length,
        y: height - 3 - value / max * (height - 6),
      })
      for (let index = 1; index < points.length; index++) {
        const before = points[index - 1], after = points[index]
        if (!before || !after) continue
        context.beginPath()
        context.moveTo(before.x, before.y)
        context.lineTo(after.x, after.y)
        context.stroke()
        context.lineTo(after.x, height)
        context.lineTo(before.x, height)
        context.closePath()
        context.globalAlpha = .12
        context.fill()
        context.globalAlpha = 1
      }
      for (const point of points) {
        if (!point) continue
        context.beginPath()
        context.arc(point.x, point.y, 2.5, 0, Math.PI * 2)
        context.fill()
      }
    }

    const observer = new ResizeObserver(draw)
    observer.observe(canvas)
    const theme = new MutationObserver(draw)
    theme.observe(document.documentElement, { attributes: true, attributeFilter: ['class'] })
    draw()
    return () => { observer.disconnect(); theme.disconnect() }
  }, [values, max])

  return <canvas ref={canvasRef} className="downloads-trend-line" aria-hidden="true" />
}
