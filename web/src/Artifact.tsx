import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react'
import { api, ApiError, codeOf, documentFormats, downloadFile, saveBlob, type ArtifactState, type Picture } from './api'
import { errorText, t } from './i18n'
import { shrink } from './image'
import { CopyButton, Markdown } from './Markdown'

const framed = new Set(['html', 'svg', 'mermaid'])
const extensions: Record<string, string> = { markdown: 'md', javascript: 'js', typescript: 'ts', python: 'py', mermaid: 'mmd', csharp: 'cs', bash: 'sh', text: 'txt' }

/** JavaScript konumunu servisin saydığı karakter sırasına çevirir. */
const runes = (text: string, at: number) => [...text.slice(0, at)].length

/** Virgül, noktalı virgül ya da sekmeyle ayrılmış tabloyu okur; ayırıcıyı ilk satırdan anlar. */
export function parseCsv(text: string): string[][] {
  const first = text.split('\n', 1)[0]!
  const sep = [';', '\t', ','].reduce((best, s) => (first.split(s).length > first.split(best).length ? s : best), ',')
  const rows: string[][] = [[]]
  let cell = ''
  let quoted = false
  const endCell = () => {
    rows.at(-1)!.push(cell)
    cell = ''
  }
  for (let i = 0; i < text.length; i++) {
    const c = text[i]!
    if (quoted) {
      if (c !== '"') cell += c
      else if (text[i + 1] === '"') cell += text[++i]!
      else quoted = false
    } else if (c === '"' && cell === '') quoted = true
    else if (c === sep) endCell()
    else if (c === '\n') {
      endCell()
      rows.push([])
    } else if (c !== '\r') cell += c
  }
  if (cell || rows.at(-1)!.length) endCell()
  return rows.filter((r) => r.length > 1 || r[0])
}

function Preview({ id, version, language, content }: { id: string; version: number; language: string; content: string }) {
  if (framed.has(language)) return <iframe className="preview" title={t('artifact.frame')} sandbox="allow-scripts" src={`/api/v1/artifacts/${id}/preview?v=${version}`} />
  if (language !== 'csv') return <div className="preview"><Markdown text={content} /></div>
  const [head, ...rows] = parseCsv(content)
  return (
    <div className="preview prose">
      <div className="table"><table>
        <thead><tr>{head?.map((c, i) => <th key={i}>{c}</th>)}</tr></thead>
        <tbody>{rows.map((r, i) => <tr key={i}>{r.map((c, j) => <td key={j}>{c}</td>)}</tr>)}</tbody>
      </table></div>
    </div>
  )
}

/** Belgeye galeriden ya da bilgisayardan görsel seçtirir. */
function PicturePicker({ onPick, attempt }: { onPick: (id: string, label: string) => void; attempt: (action: () => Promise<void>) => Promise<boolean> }) {
  const [pictures, setPictures] = useState<Picture[]>([])
  // Misafirin galerisi yoktur; dosya yine eklenir.
  useEffect(() => void api.pictures().then((page) => setPictures(page.pictures.filter((p) => p.imageId)), () => undefined), [])
  return (
    <div className="picker">
      <label>{t('artifact.pictureFile')}
        <input type="file" accept="image/*" onChange={(e) => {
          const file = e.target.files?.[0]
          if (!file) return
          void attempt(async () => {
            const data = await shrink(file).catch(() => { throw new ApiError('bad_image') })
            onPick((await api.addImage(data)).id, file.name.replace(/\.\w+$/, ''))
          })
        }} />
      </label>
      {pictures.length > 0 && <ul aria-label={t('artifact.gallery')}>{pictures.map((p) => <li key={p.id}><button type="button" aria-label={p.prompt || t('edit.upscaled')} onClick={() => onPick(p.imageId!, p.prompt)}><img src={`/api/v1/images/${p.imageId}/thumbnail`} alt="" loading="lazy" /></button></li>)}</ul>}
    </div>
  )
}

/** Sohbetin yanındaki çalışma. Model yalnızca seçili bölümü değiştirir (ADR-0020). */
export function ArtifactPanel({ id, model, onClose, onDeleted, reading = false }: { reading?: boolean; id: string; model: string; onClose: () => void; onDeleted: () => void }) {
  const [state, setState] = useState<ArtifactState | null>(null)
  const [old, setOld] = useState<{ n: number; content: string } | null>(null)
  const [draft, setDraft] = useState('')
  const [span, setSpan] = useState<[number, number]>([0, 0])
  const [request, setRequest] = useState('')
  const [preview, setPreview] = useState(reading)
  const [asking, setAsking] = useState(false)
  const [picking, setPicking] = useState(false)
  const [converting, setConverting] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  const shown = useRef(0) // taslağın dayandığı sürüm
  const area = useRef<HTMLTextAreaElement | null>(null)
  // React'in onSelect'i her seçimi haber vermez; tarayıcının kendi olayı dinlenir.
  const attachArea = useCallback((el: HTMLTextAreaElement | null) => {
    area.current = el
    if (!el) return
    const read = () => setSpan([el.selectionStart, el.selectionEnd])
    const events = ['select', 'selectionchange', 'keyup', 'pointerup']
    events.forEach((name) => el.addEventListener(name, read))
    return () => {
      area.current = null
      events.forEach((name) => el.removeEventListener(name, read))
    }
  }, [])

  const show = useCallback((next: ArtifactState) => {
    setState(next)
    if (shown.current !== next.artifact.version) {
      shown.current = next.artifact.version
      setDraft(next.artifact.content)
      setSpan([0, 0])
    }
  }, [])
  const attempt = useCallback(async (action: () => Promise<void>) => {
    setFailure(null)
    try {
      await action()
      return true
    } catch (e) {
      setFailure(codeOf(e))
      return false
    }
  }, [])
  useEffect(() => void attempt(async () => show(await api.artifact(id))), [attempt, id, show])
  const running = state?.edit.running ?? false
  useEffect(() => {
    if (!running) return
    const timer = setInterval(() => void api.artifact(id).then(show, () => undefined), 1000)
    return () => clearInterval(timer)
  }, [id, running, show])
  const content = old?.content ?? draft
  const canPreview = useMemo(() => state && (framed.has(state.artifact.language) || ['markdown', 'csv'].includes(state.artifact.language)), [state])

  if (!state) return <aside className="panel" aria-label={t('artifact.panel')}>{failure ? <p className="warning" role="alert">{errorText(failure)}</p> : <p className="state">{t('chat.loading')}</p>}<button type="button" className="quiet" onClick={onClose}>{t('artifact.close')}</button></aside>

  const { artifact: a, versions, edit } = state
  const dirty = draft !== a.content
  /** Kaydedilmemiş yazıyı sürüm yapar, güncel sürüm numarasını döner. */
  const save = async () => {
    if (!dirty) return a.version
    const next = await api.addVersion(id, a.version, draft)
    show(next)
    return next.artifact.version
  }
  const change = (e: FormEvent) => {
    e.preventDefault()
    if (!request.trim() || running) return
    const el = area.current
    const chosen = el && el.selectionStart !== el.selectionEnd ? [el.selectionStart, el.selectionEnd] : span
    const [from, to] = chosen[0] === chosen[1] ? [0, draft.length] : (chosen as [number, number])
    void attempt(async () => {
      const base = await save()
      show(await api.editArtifact(id, { base, from: runes(draft, from), to: runes(draft, to), request: request.trim(), model }))
      setRequest('')
      setPreview(false)
    })
  }
  /** Metni imlecin olduğu yere ayrı paragraf olarak koyar. */
  const insert = (text: string) => {
    const at = area.current?.selectionEnd ?? draft.length
    const before = draft.slice(0, at).trimEnd()
    const after = draft.slice(at).trimStart()
    setDraft(`${before}${before && '\n\n'}${text}${after && '\n\n'}${after}`)
    setSpan([0, 0])
    setPicking(false)
  }
  const pick = (n: number) => void attempt(async () => setOld(n === a.version ? null : { n, content: (await api.version(id, n)).content }))
  const download = () => saveBlob(new Blob([content], { type: 'text/plain' }), `${a.title.replace(/[\\/:*?"<>|]/g, ' ').trim() || 'metin'}.${extensions[a.language] ?? a.language}`)
  const convert = (format: string) => void attempt(async () => {
    setConverting(true)
    try {
      await downloadFile(`/artifacts/${id}/export?format=${format}&v=${old?.n ?? await save()}`)
    } finally {
      setConverting(false)
    }
  })

  return (
    <aside className="panel" aria-label={t('artifact.panel')}>
      <header>
        <h2>{a.title}</h2>
        <button type="button" className="quiet" onClick={onClose}>{t('artifact.close')}</button>
      </header>
      <div className="actions">
        <select aria-label={t('artifact.version')} value={old?.n ?? a.version} disabled={running || dirty} onChange={(e) => pick(Number(e.target.value))}>
          {versions.map((v) => <option key={v.n} value={v.n}>{t(v.note ? 'artifact.versionNote' : 'artifact.versionPlain', { n: String(v.n), note: v.note.slice(0, 40) })}</option>)}
        </select>
        {canPreview && <button type="button" className="quiet" aria-pressed={preview} onClick={() => void attempt(async () => { if (!preview && !old) await save(); setPreview(!preview) })}>{t(preview ? 'artifact.source' : 'artifact.preview')}</button>}
        <CopyButton label={t('artifact.copy')} text={() => content} />
        <button type="button" className="quiet" onClick={download}>{t('artifact.download')}</button>
        {a.language === 'markdown' && (
          <select aria-label={t('export.as')} value="" disabled={converting || running} onChange={(e) => convert(e.target.value)}>
            <option value="" disabled>{t(converting ? 'export.busy' : 'export.as')}</option>
            {documentFormats.map((f) => <option key={f} value={f}>{t(`export.${f}`)}</option>)}
          </select>
        )}
        <button type="button" className="quiet danger" onClick={() => setAsking(true)}>{t('models.delete')}</button>
      </div>
      {asking && (
        <div className="confirm">
          <p>{t('artifact.confirm')}</p>
          <button type="button" className="stop" onClick={() => void attempt(async () => { await api.deleteArtifact(id); onDeleted() })}>{t('models.delete')}</button>
          <button type="button" className="quiet" onClick={() => setAsking(false)}>{t('models.keep')}</button>
        </div>
      )}
      {a.language === 'markdown' && !preview && !old && !running && (
        <div className="actions">
          <button type="button" className="quiet" aria-expanded={picking} onClick={() => setPicking(!picking)}>{t('artifact.addPicture')}</button>
          <button type="button" className="quiet" title={t('artifact.noteHelp')} onClick={() => insert(`> ${t('artifact.note')} `)}>{t('artifact.addNote')}</button>
        </div>
      )}
      {picking && !preview && !old && !running && <PicturePicker attempt={attempt} onPick={(picture, label) => insert(`![${label.replace(/[\[\]\\\s]+/g, ' ').trim().slice(0, 100)}](/api/v1/images/${picture})`)} />}
      {(failure ?? edit.errorCode) && <p className="warning" role="alert">{errorText((failure ?? edit.errorCode)!)}</p>}
      {preview ? (
        <Preview id={id} version={old?.n ?? a.version} language={a.language} content={content} />
      ) : (
        <textarea
          ref={attachArea}
          className={a.language === 'markdown' ? 'source' : 'source mono'}
          aria-label={t('artifact.text')}
          value={content}
          readOnly={running || old !== null}
          spellCheck={a.language === 'markdown'}
          onChange={(e) => { setDraft(e.target.value); setSpan([0, 0]) }}
        />
      )}
      {old ? (
        <div className="buttons">
          <button type="button" className="send" onClick={() => void attempt(async () => { show(await api.addVersion(id, a.version, old.content, t('artifact.restored', { n: String(old.n) }))); setOld(null) })}>{t('artifact.restore')}</button>
        </div>
      ) : running ? (
        <div className="buttons">
          <p className="waiting" role="status">{t('artifact.running')}</p>
          <button type="button" className="stop" onClick={() => void attempt(async () => { await api.cancelEdit(id); show(await api.artifact(id)) })}>{t('composer.stop')}</button>
        </div>
      ) : (
        <form onSubmit={change}>
          <p className="help">{span[0] === span[1] ? t('artifact.whole') : t('artifact.selected', { count: String(runes(draft.slice(...span), span[1] - span[0])) })}</p>
          <input aria-label={t('artifact.request')} placeholder={t('artifact.requestHint')} maxLength={2000} value={request} onChange={(e) => setRequest(e.target.value)} />
          <div className="buttons">
            <button type="submit" className="send" disabled={!request.trim() || !model}>{t('artifact.change')}</button>
            {dirty && <button type="button" className="release" onClick={() => void attempt(async () => void (await save()))}>{t('form.save')}</button>}
          </div>
        </form>
      )}
    </aside>
  )
}
