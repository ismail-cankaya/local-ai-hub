import { useEffect, useRef, useState, type FormEvent, type PointerEvent } from 'react'
import { type PictureEdit } from './api'
import { t } from './i18n'
import { drawStroke, exportMask, type Stroke } from './mask'

interface Props {
  source: { imageId: string; width: number; height: number }
  /** Yeniden kullanılan tarif. */
  prompt?: string
  onSubmit: (edit: PictureEdit) => Promise<unknown>
  onBack: () => void
}

/** Tarifle düzenleme; istenirse yalnızca fırçayla seçilen alan değişir. */
export function PictureEditor({ source, prompt: initial = '', onSubmit, onBack }: Props) {
  const [prompt, setPrompt] = useState(initial)
  const [area, setArea] = useState(false)
  const [brush, setBrush] = useState(0.08)
  const [strokes, setStrokes] = useState<Stroke[]>([])
  const [busy, setBusy] = useState(false)
  const canvas = useRef<HTMLCanvasElement>(null)
  const drawing = useRef(false)

  useEffect(() => {
    const context = canvas.current?.getContext('2d')
    if (!context) return
    context.clearRect(0, 0, source.width, source.height)
    for (const s of strokes) drawStroke(context, s, source, '#0b7f7a')
  }, [strokes, source, area])

  const point = (e: PointerEvent<HTMLCanvasElement>): [number, number] => {
    const box = e.currentTarget.getBoundingClientRect()
    return [(e.clientX - box.left) / box.width, (e.clientY - box.top) / box.height]
  }
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    await onSubmit({ kind: 'edit', source: source.imageId, prompt, ...(area && { mask: exportMask(strokes, source) }) })
    setBusy(false)
  }
  return (
    <form className="fields picture-editor" onSubmit={submit}>
      <button type="button" className="quiet" onClick={onBack}>{t('pictures.back')}</button>
      <div className="canvas" style={{ aspectRatio: `${source.width} / ${source.height}`, maxWidth: `min(100%, calc(60vh * ${source.width / source.height}))` }}>
        <img src={`/api/v1/images/${source.imageId}`} alt={t('edit.source')} />
        {area && (
          <canvas
            ref={canvas}
            width={source.width}
            height={source.height}
            aria-label={t('edit.canvas')}
            onPointerDown={(e) => {
              e.currentTarget.setPointerCapture?.(e.pointerId)
              drawing.current = true
              const p = point(e)
              setStrokes((s) => [...s, { size: brush, points: [p] }])
            }}
            onPointerMove={(e) => {
              if (!drawing.current) return
              const p = point(e)
              setStrokes((s) => [...s.slice(0, -1), { ...s.at(-1)!, points: [...s.at(-1)!.points, p] }])
            }}
            onPointerUp={() => { drawing.current = false }}
            onPointerCancel={() => { drawing.current = false }}
          />
        )}
      </div>
      <fieldset className="choices">
        <legend>{t('edit.where')}</legend>
        <label><input type="radio" name="area" checked={!area} onChange={() => setArea(false)} />{t('edit.whole')}</label>
        <label><input type="radio" name="area" checked={area} onChange={() => setArea(true)} />{t('edit.selected')}</label>
      </fieldset>
      {area && (
        <>
          <p className="help">{t('edit.paint')}</p>
          <div className="actions">
            <label>{t('edit.brush')}<input type="range" min={0.02} max={0.25} step={0.01} value={brush} onChange={(e) => setBrush(Number(e.target.value))} /></label>
            <button type="button" className="quiet" disabled={!strokes.length} onClick={() => setStrokes(strokes.slice(0, -1))}>{t('edit.undo')}</button>
            <button type="button" className="quiet" disabled={!strokes.length} onClick={() => setStrokes([])}>{t('edit.clear')}</button>
          </div>
        </>
      )}
      <label>{t('edit.prompt')}
        <textarea rows={2} maxLength={4000} value={prompt} placeholder={t('edit.example')} onChange={(e) => setPrompt(e.target.value)} />
      </label>
      <div className="actions"><button type="submit" className="send" disabled={busy || !prompt.trim() || (area && !strokes.length)}>{t('edit.start')}</button></div>
    </form>
  )
}
