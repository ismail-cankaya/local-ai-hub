import { useState, type FormEvent } from 'react'
import { api, codeOf, type Memories, type Memory } from './api'
import { errorText, t } from './i18n'

const LIMIT = 200

interface Props {
  memories: Memories
  onMemories: (m: Memories) => void
}

export function MemoryPage({ memories: { memories, suggest }, onMemories }: Props) {
  const [text, setText] = useState('')
  const [failure, setFailure] = useState<string | null>(null)
  const run = async (action: () => Promise<Memories>) => {
    setFailure(null)
    try {
      onMemories(await action())
      return true
    } catch (e) {
      setFailure(codeOf(e))
      return false
    }
  }
  return (
    <main className="page">
      <div className="column">
        <h1>{t('memory.title')}</h1>
        <p className="lead">{t('memory.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        <form className="fields" onSubmit={async (e) => { e.preventDefault(); if (text.trim() && (await run(() => api.saveMemory(text.trim())))) setText('') }}>
          <label>{t('memory.new')}<input value={text} maxLength={LIMIT} placeholder={t('memory.hint')} onChange={(e) => setText(e.target.value)} /></label>
          <div className="buttons"><button type="submit" className="send" disabled={!text.trim()}>{t('memory.add')}</button></div>
        </form>
        <label className="toggle"><input type="checkbox" checked={suggest} onChange={(e) => void run(() => api.setMemorySuggestions(e.target.checked))} />{t('memory.suggest')}</label>
        {memories.length === 0 && <p className="help">{t('memory.empty')}</p>}
        <ul className="devices">
          {memories.map((m) => <Entry key={m.id} memory={m} run={run} />)}
        </ul>
      </div>
    </main>
  )
}

function Entry({ memory: m, run }: { memory: Memory; run: (action: () => Promise<Memories>) => Promise<boolean> }) {
  const [draft, setDraft] = useState<string | null>(null)
  const save = async (e: FormEvent) => {
    e.preventDefault()
    if (draft?.trim() && (await run(() => api.saveMemory(draft.trim(), m.id)))) setDraft(null)
  }
  if (draft !== null) {
    return (
      <li>
        <form className="fields" onSubmit={save}>
          <label>{t('memory.one')}<input value={draft} maxLength={LIMIT} autoFocus onChange={(e) => setDraft(e.target.value)} /></label>
          <div className="buttons">
            <button type="submit" className="send" disabled={!draft.trim()}>{t('form.save')}</button>
            <button type="button" className="quiet" onClick={() => setDraft(null)}>{t('models.keep')}</button>
          </div>
        </form>
      </li>
    )
  }
  return (
    <li>
      <p className="clamp">{m.text}</p>
      <div className="actions">
        {m.suggested && <span>{t('memory.waiting')}</span>}
        {m.suggested && <button type="button" className="quiet" onClick={() => void run(() => api.saveMemory(m.text, m.id))}>{t('memory.approve')}</button>}
        <button type="button" className="quiet" onClick={() => setDraft(m.text)}>{t('form.edit')}</button>
        <button type="button" className="quiet danger" onClick={() => void run(() => api.deleteMemory(m.id))}>{t('models.delete')}</button>
      </div>
    </li>
  )
}

/** Asistanın önerdiği hatırayı sorar; onaylanmadan hiçbir yerde kullanılmaz. */
export function Suggestion({ memories, onMemories, attempt }: Props & { attempt: (action: () => Promise<unknown>) => Promise<boolean> }) {
  const m = memories.memories.find((x) => x.suggested)
  if (!m) return null
  return (
    <section className="suggestion" aria-label={t('memory.suggestion')}>
      <p>{t('memory.ask', { text: m.text })}</p>
      <button type="button" className="release" onClick={() => void attempt(async () => onMemories(await api.saveMemory(m.text, m.id)))}>{t('memory.approve')}</button>
      <button type="button" className="quiet" onClick={() => void attempt(async () => onMemories(await api.deleteMemory(m.id)))}>{t('memory.reject')}</button>
    </section>
  )
}
