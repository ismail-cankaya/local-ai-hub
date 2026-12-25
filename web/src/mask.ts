/** Fırça izi; noktalar ve kalınlık görselin kenarlarına göre 0-1 arasıdır. */
export interface Stroke {
  size: number
  points: [number, number][]
}

interface Size {
  width: number
  height: number
}

export function drawStroke(context: CanvasRenderingContext2D, { size, points }: Stroke, { width, height }: Size, color: string) {
  context.strokeStyle = color
  context.lineWidth = size * Math.max(width, height)
  context.lineCap = context.lineJoin = 'round'
  context.beginPath()
  const [x, y] = points[0]!
  context.moveTo(x * width, y * height)
  // Tek dokunuş da iz bırakır.
  for (const [px, py] of points.length > 1 ? points.slice(1) : points) context.lineTo(px * width, py * height)
  context.stroke()
}

/** Seçimi siyah üstüne beyaz PNG yapar, base64 döner. */
export function exportMask(strokes: Stroke[], size: Size): string {
  const canvas = document.createElement('canvas')
  canvas.width = size.width
  canvas.height = size.height
  const context = canvas.getContext('2d')!
  context.fillRect(0, 0, size.width, size.height)
  for (const s of strokes) drawStroke(context, s, size, '#fff')
  return canvas.toDataURL('image/png').split(',')[1]!
}
