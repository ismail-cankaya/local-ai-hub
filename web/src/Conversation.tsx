import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { imageUrl, type Message } from './api'
import { Calls } from './Calls'
import { cited } from './citations'
import { follow } from './hooks'
import { errorText, t } from './i18n'
import { stopSpeaking, useSpeaking } from './speaker'
import { CopyButton, Markdown, type OpenArtifact } from './Markdown'

const LOADING_AFTER = 4000

function Waiting() {
  const [long, setLong] = useState(false)
  useEffect(() => {
    const timer = setTimeout(() => setLong(true), LOADING_AFTER)
    return () => clearTimeout(timer)
  }, [])
  return <p className="waiting" role="status">{t(long ? 'answer.loading' : 'answer.thinking')}</p>
}

function note(m: Message): string | null {
  switch (m.status) {
    case 'failed':
      return errorText(m.errorCode ?? 'unknown')
    case 'cancelled':
      return t('status.cancelled')
    case 'interrupted':
      return t('status.interrupted')
    case 'truncated':
      return t('status.truncated')
    default:
      return null
  }
}

/** Aynı yerdeki seçenekler arasında gezer (düzenlenmiş sorular, yeniden üretilmiş cevaplar). */
function Branches({ message: m, onBranch }: { message: Message; onBranch?: (id: string) => void }) {
  const all = m.siblings ?? []
  const at = all.indexOf(m.id)
  if (all.length < 2 || at < 0) return null
  const step = (to: number, label: string, sign: string) => (
    <button type="button" className="quiet" aria-label={label} disabled={!onBranch || !all[to]} onClick={() => all[to] && onBranch?.(all[to])}>{sign}</button>
  )
  return (
    <span className="branches">
      {step(at - 1, t('branch.previous'), '‹')}
      <span>{`${at + 1} / ${all.length}`}</span>
      {step(at + 1, t('branch.next'), '›')}
    </span>
  )
}

function Question({ message: m, onEdit, onBranch }: { message: Message; onEdit?: (id: string, text: string) => Promise<boolean>; onBranch?: (id: string) => void }) {
  const [draft, setDraft] = useState<string | null>(null)
  if (draft !== null) {
    return (
      <form className="fields" onSubmit={async (e) => { e.preventDefault(); if (await onEdit?.(m.id, draft.trim())) setDraft(null) }}>
        <label>{t('question.draft')}<textarea rows={3} autoFocus value={draft} onChange={(e) => setDraft(e.target.value)} /></label>
        <p className="help">{t('question.help')}</p>
        <div className="buttons">
          <button type="submit" className="send" disabled={!onEdit || !draft.trim()}>{t('question.resend')}</button>
          <button type="button" className="quiet" onClick={() => setDraft(null)}>{t('models.keep')}</button>
        </div>
      </form>
    )
  }
  return (
    <div className="ask">
      <h2 className={m.content.length > 160 ? 'question long' : 'question'}>{m.content}</h2>
      {m.skill && <p className="help">{t('question.skill', { name: m.skill })}</p>}
      {m.images && (
        <div className="images">
          {m.images.map((i) => (
            <a key={i.id} href={imageUrl(i)} target="_blank" rel="noreferrer"><img src={imageUrl(i)} width={i.width} height={i.height} alt={t('image.asked')} /></a>
          ))}
        </div>
      )}
      {m.files && (
        <p className="files">
          {m.files.map((f) => <a key={f.id} href={`/files/${f.id}`} onClick={follow}>{f.name}</a>)}
        </p>
      )}
      <Branches message={m} onBranch={onBranch} />
      {onEdit && <button type="button" className="quiet" onClick={() => setDraft(m.content)}>{t('question.edit')}</button>}
    </div>
  )
}

/** Cevabın dayandığı bölümler; metinde numarası geçen varsa yalnızca onlar. */
function Sources({ message: m, open, onToggle }: { message: Message; open: number | null; onToggle: (n: number | null) => void }) {
  if (!m.sources?.length || m.status === 'running') return null
  const used = cited(m.content)
  const shown = m.sources.some((s) => used.has(s.n)) ? m.sources.filter((s) => used.has(s.n)) : m.sources
  return (
    <section className="sources" aria-label={t('source.title')}>
      <ol>
        {shown.map((s) => (
          <li key={s.n} value={s.n}>
            <button type="button" className="quiet" aria-expanded={open === s.n} onClick={() => onToggle(open === s.n ? null : s.n)}>{`${s.name}, ${s.label}`}</button>
            {open === s.n && <blockquote>{s.text}</blockquote>}
            {open === s.n && s.url && <a href={s.url} target="_blank" rel="noreferrer noopener">{t('web.open')}</a>}
          </li>
        ))}
      </ol>
    </section>
  )
}

function SpeakButton({ id, onSpeak }: { id: string; onSpeak: (id: string) => void }) {
  const speaking = useSpeaking() === id
  return <button type="button" className="quiet" onClick={() => (speaking ? stopSpeaking() : onSpeak(id))}>{t(speaking ? 'voice.stop' : 'voice.read')}</button>
}

function Answer({ message: m, onRegenerate, onBranch, onOpen, onSpeak }: { message: Message; onSpeak?: (id: string) => void; onOpen?: OpenArtifact; onRegenerate?: () => void; onBranch?: (id: string) => void }) {
  const text = note(m)
  const [source, setSource] = useState<number | null>(null)
  return (
    <article className="answer" aria-busy={m.status === 'running'}>
      {m.calls && <Calls calls={m.calls} runId={m.status === 'running' ? m.runId : undefined} />}
      {m.content ? <Markdown text={m.content} sources={m.sources?.length} onSource={setSource} onOpen={m.status === 'running' ? undefined : onOpen} /> : m.status === 'running' && !m.calls?.some((c) => c.status === 'waiting') && (m.reading?.total ? <p className="waiting" role="status">{t('answer.reading', { at: String(m.reading.done + 1), total: String(m.reading.total) })}</p> : m.searchQuery ? <p className="waiting" role="status">{t(m.searchQuery.startsWith('http') ? 'web.opening' : 'web.running', { query: m.searchQuery })}</p> : m.queued ? <p className="waiting" role="status">{t('answer.queued')}</p> : <Waiting />)}
      {text && <p className={m.status === 'failed' ? 'note failed' : 'note'}>{text}</p>}
      {m.searchQuery && m.status !== 'running' && <p className="note">{t(m.searchQuery.startsWith('http') ? 'web.opened' : 'web.sent', { query: m.searchQuery })}</p>}
      {m.flagged && m.status !== 'running' && (
        <details className="flagged">
          <summary>{t('flagged.title', { count: m.flagged.length })}</summary>
          <p className="help">{t('flagged.help')}</p>
          <ul>{m.flagged.map((f, i) => <li key={i}><strong>{[f.name, f.label].filter(Boolean).join(', ')}</strong><blockquote>{f.text}</blockquote></li>)}</ul>
        </details>
      )}
      <Sources message={m} open={source} onToggle={setSource} />
      {m.status === 'running' && m.content && onSpeak && <footer><SpeakButton id={m.id} onSpeak={onSpeak} /></footer>}
      {m.status !== 'running' && (
        <footer>
          <Branches message={m} onBranch={onBranch} />
          {m.content && onSpeak && <SpeakButton id={m.id} onSpeak={onSpeak} />}
          {m.content && <CopyButton label={t('answer.copy')} text={() => m.content} />}
          {onOpen && m.content && <button type="button" className="quiet" onClick={() => onOpen(m.content, 'markdown')}>{t('artifact.open')}</button>}
          {onRegenerate && <button type="button" className="quiet" onClick={onRegenerate}>{t('answer.regenerate')}</button>}
          {m.model && <span className="model">{m.model}</span>}
        </footer>
      )}
    </article>
  )
}

interface Props {
  onSpeak?: (id: string) => void
  onOpen?: OpenArtifact
  messages: Message[]
  header?: ReactNode
  footer?: ReactNode
  onRegenerate?: (id: string) => void
  onEdit?: (id: string, text: string) => Promise<boolean>
  onBranch?: (id: string) => void
}

export function Conversation({ onSpeak, onOpen, messages, header, footer, onRegenerate, onEdit, onBranch }: Props) {
  const scroller = useRef<HTMLDivElement>(null)
  const pinned = useRef(true)
  // Kullanıcı yukarı kaydırdıysa akan cevap onu aşağı çekmez.
  useLayoutEffect(() => {
    const el = scroller.current
    if (el && pinned.current) el.scrollTop = el.scrollHeight
  }, [messages])
  return (
    <div
      className="scroller"
      ref={scroller}
      onScroll={(e) => {
        const el = e.currentTarget
        pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < 60
      }}
    >
      <div className="column">
        {header}
        {messages.map((m, i) =>
          m.role === 'user' ? (
            <Question key={m.id} message={m} onEdit={onEdit} onBranch={onBranch} />
          ) : (
            <Answer onSpeak={onSpeak} onOpen={onOpen} key={m.id} message={m} onBranch={onBranch} onRegenerate={onRegenerate && i === messages.length - 1 ? () => onRegenerate(m.id) : undefined} />
          ),
        )}
        {footer}
      </div>
    </div>
  )
}
