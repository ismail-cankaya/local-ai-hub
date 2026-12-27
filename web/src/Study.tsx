import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, codeOf, documentFormats, downloadFile, type FileInfo, type Model, type Study, type StudyItem, type StudyKind } from './api'
import { follow, navigate } from './hooks'
import { errorText, t } from './i18n'
import { MAX_FILE_BYTES, toBase64 } from './image'
import { playAll, stopSpeaking, useSpeaking } from './speaker'

const kinds = ['cards', 'questions', 'summary'] as const

/** Notu, alıntının geçtiği yerde açan adres. */
export const quoteLink = (fileId: string, item: Pick<StudyItem, 'part' | 'quote'>) => `/files/${fileId}#part-${item.part}?${encodeURIComponent(item.quote)}`

/** Ders notundan kart, soru ve özet çıkarır; hazır setleri listeler. */
export function StudyPage({ fileId, models, model, onModel }: { fileId?: string; models: Model[] | null; model: string; onModel: (name: string) => void }) {
  const [list, setList] = useState<Study[] | null>(null)
  const [note, setNote] = useState<FileInfo | null>(null)
  const [kind, setKind] = useState<StudyKind>('cards')
  const [count, setCount] = useState(10)
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  const attempt = useCallback(async (action: () => Promise<unknown>) => {
    setFailure(null)
    setBusy(true)
    try {
      await action()
    } catch (e) {
      setFailure(codeOf(e))
    } finally {
      setBusy(false)
    }
  }, [])
  useEffect(() => void attempt(async () => {
    if (fileId) setNote((await api.file(fileId)).file)
    setList(await api.studies())
  }), [attempt, fileId])
  const start = (e: FormEvent) => {
    e.preventDefault()
    void attempt(async () => navigate(`/study/${(await api.addStudy({ fileId: note!.id, kind, model, count })).id}`))
  }
  return (
    <main className="page">
      <div className="column">
        <h1>{t('study.title')}</h1>
        <p className="lead">{t('study.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        <form className="fields" onSubmit={start}>
          <div className="row">
            <span>{note ? note.name : t('study.noNote')}</span>
            <label className="attach">
              {t(note ? 'study.otherNote' : 'study.note')}
              <input type="file" aria-label={t('study.note')} disabled={busy} onChange={(e) => {
                const file = e.target.files?.[0]
                e.target.value = ''
                if (file) void attempt(async () => {
                  if (file.size > MAX_FILE_BYTES) return setFailure('file_too_big')
                  setNote(await api.addFile(file.name, await toBase64(file)))
                })
              }} />
            </label>
          </div>
          <fieldset className="choices">
            <legend>{t('study.kind')}</legend>
            {kinds.map((k) => <label key={k}><input type="radio" name="kind" checked={kind === k} onChange={() => setKind(k)} /><span>{t(`study.kind.${k}`)}</span></label>)}
          </fieldset>
          <label>{t(kind === 'summary' ? 'study.sentences' : 'study.count')}<input type="number" min={1} max={40} required value={count || ''} onChange={(e) => setCount(Number(e.target.value))} /></label>
          <label>{t('composer.model')}<select value={model} onChange={(e) => onModel(e.target.value)}>{models?.map((m) => <option key={m.name}>{m.name}</option>)}</select></label>
          <div className="buttons"><button type="submit" className="send" disabled={busy || !note || !model}>{t('study.start')}</button></div>
        </form>
        {list && list.length > 0 && (
          <section>
            <h2>{t('study.sets')}</h2>
            <ul className="devices">
              {list.map((x) => (
                <li key={x.id}>
                  <div className="row">
                    <a href={`/study/${x.id}`} onClick={follow}>{x.fileName}</a>
                    <span>{x.status === 'running' ? t('study.running', { n: x.count, wanted: x.wanted }) : x.due > 0 ? t('study.due', { n: x.due }) : t('study.size', { n: x.count })}</span>
                  </div>
                  <p>{t(`study.kind.${x.kind}`)}</p>
                </li>
              ))}
            </ul>
          </section>
        )}
      </div>
    </main>
  )
}

function Source({ fileId, item }: { fileId: string; item: StudyItem }) {
  return (
    <figure className="source-quote">
      <blockquote>{item.quote}</blockquote>
      <figcaption><a href={quoteLink(fileId, item)} onClick={follow}>{t('study.place', { label: item.label })}</a></figcaption>
    </figure>
  )
}

/** Sırası gelen maddeleri birer birer sorar; bilinmeyen madde sona eklenir. */
function Session({ study, items, attempt, onDone }: { study: Study; items: StudyItem[]; attempt: (action: () => Promise<unknown>) => Promise<boolean>; onDone: () => void }) {
  const [queue, setQueue] = useState(() => items.filter((i) => i.dueAt <= Date.now()).map((i) => i.n))
  const [shown, setShown] = useState(false)
  const [picked, setPicked] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const item = items.find((i) => i.n === queue[0])
  if (!item) return null
  const next = async (known: boolean) => {
    setBusy(true)
    const saved = await attempt(() => api.reviewStudy(study.id, item.n, known))
    setBusy(false)
    if (!saved) return
    const rest = queue.slice(1)
    if (!known) rest.push(item.n)
    setQueue(rest)
    setShown(false)
    setPicked(null)
    if (rest.length === 0) onDone()
  }
  const open = shown || picked !== null
  const right = picked === item.answer
  return (
    <section className="card" aria-label={t('study.card')}>
      <p className="help">{t('study.left', { n: queue.length })}</p>
      <h2>{item.question}</h2>
      {item.options && (
        <div className="options">
          {item.options.map((o) => (
            <button key={o} type="button" disabled={open} className={open && o === item.answer ? 'right' : o === picked ? 'wrong' : ''} onClick={() => setPicked(o)}>{o}</button>
          ))}
        </div>
      )}
      {open && (
        <div role="status">
          <p className="verdict">{item.options ? t(right ? 'study.correct' : 'study.incorrect', { answer: item.answer }) : item.answer}</p>
          <Source fileId={study.fileId} item={item} />
        </div>
      )}
      <div className="buttons">
        {!open && !item.options && <button key="show" type="button" className="send" autoFocus onClick={() => setShown(true)}>{t('study.show')}</button>}
        {open && item.options && <button key="next" type="button" className="send" autoFocus disabled={busy} onClick={() => void next(right)}>{t('study.next')}</button>}
        {open && !item.options && (
          <>
            <button key="yes" type="button" className="send" autoFocus disabled={busy} onClick={() => void next(true)}>{t('study.known')}</button>
            <button key="no" type="button" className="quiet" disabled={busy} onClick={() => void next(false)}>{t('study.unknown')}</button>
          </>
        )}
      </div>
    </section>
  )
}

export function StudySetPage({ id, canSpeak }: { id: string; canSpeak: boolean }) {
  const [data, setData] = useState<{ study: Study; items: StudyItem[] } | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const [asking, setAsking] = useState(false)
  const [round, setRound] = useState(0)
  const playing = useSpeaking() === id
  const load = useCallback(async () => setData(await api.study(id)), [id])
  const attempt = useCallback(async (action: () => Promise<unknown>) => {
    setFailure(null)
    try {
      await action()
      return true
    } catch (e) {
      setFailure(codeOf(e))
      return false
    }
  }, [])
  useEffect(() => {
    void attempt(load)
    return stopSpeaking
  }, [attempt, load])
  const running = data?.study.status === 'running'
  useEffect(() => {
    if (!running) return
    const timer = setInterval(() => void load().catch(() => undefined), 1500)
    return () => clearInterval(timer)
  }, [running, load])
  if (!data) return <main className="page"><div className="column">{failure ? <p className="warning" role="alert">{errorText(failure)}</p> : <p className="state">{t('chat.loading')}</p>}</div></main>
  const { study: x, items } = data
  const summary = x.kind === 'summary'
  const due = !running && !summary && items.some((i) => i.dueAt <= Date.now())
  return (
    <main className="page">
      <div className="column">
        <a className="quiet" href="/study" onClick={follow}>{t('study.all')}</a>
        <h1>{x.fileName}</h1>
        <p className="lead">{t(`study.kind.${x.kind}`)}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        {running && (
          <div className="buttons">
            <p className="waiting" role="status">{t('study.running', { n: items.length, wanted: x.wanted })}</p>
            <button type="button" className="stop" onClick={() => void attempt(async () => { await api.cancelStudy(id); await load() })}>{t('composer.stop')}</button>
          </div>
        )}
        {(x.status === 'cancelled' || x.status === 'interrupted') && <p className="note">{t('study.stopped')}</p>}
        {x.status === 'failed' && <p className="warning" role="alert">{errorText(x.errorCode ?? 'unknown')}</p>}
        {!running && x.dropped > 0 && items.length > 0 && <p className="help">{t('study.dropped', { n: x.dropped })}</p>}
        {due && <Session key={round} study={x} items={items} attempt={attempt} onDone={() => void attempt(async () => { await load(); setRound(round + 1) })} />}
        {!running && !summary && !due && items.length > 0 && <p role="status">{t('study.finished')}</p>}
        {summary && items.length > 0 && (
          <>
            {!running && (canSpeak ? (
              <div className="buttons">
                {playing
                  ? <button type="button" className="stop" onClick={stopSpeaking}>{t('voice.stop')}</button>
                  : <button type="button" className="send" onClick={() => void attempt(() => playAll(id, (n, signal) => api.studySentence(id, n, signal)))}>{t('voice.read')}</button>}
              </div>
            ) : <p className="help">{t('study.noVoice')}</p>)}
            <div className="summary">
              {items.map((i) => <details key={i.n}><summary>{i.answer}</summary><Source fileId={x.fileId} item={i} /></details>)}
            </div>
          </>
        )}
        {!running && !summary && items.length > 0 && (
          <details className="all">
            <summary>{t('study.list', { n: items.length })}</summary>
            <ol>
              {items.map((i) => <li key={i.n}><p><b>{i.question}</b></p><p>{i.answer}</p><Source fileId={x.fileId} item={i} /></li>)}
            </ol>
          </details>
        )}
        <div className="actions">
          {!running && items.length > 0 && documentFormats.filter((f) => f !== 'pptx').map((f) => <button key={f} type="button" className="quiet" onClick={() => void attempt(() => downloadFile(`/studies/${id}/export?format=${f}`))}>{t(`export.${f}`)}</button>)}
          <button type="button" className="quiet danger" onClick={() => setAsking(true)}>{t('models.delete')}</button>
        </div>
        {asking && (
          <div className="confirm">
            <p>{t('study.confirm')}</p>
            <button type="button" className="stop" onClick={() => void attempt(async () => { await api.deleteStudy(id); navigate('/study') })}>{t('models.delete')}</button>
            <button type="button" className="quiet" onClick={() => setAsking(false)}>{t('models.keep')}</button>
          </div>
        )}
      </div>
    </main>
  )
}
