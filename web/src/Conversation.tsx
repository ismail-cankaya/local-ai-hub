import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import type { Message } from './api'
import { errorText, t } from './i18n'
import { CopyButton, Markdown } from './Markdown'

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

function Answer({ message: m, onRegenerate }: { message: Message; onRegenerate?: () => void }) {
  const text = note(m)
  return (
    <article className="answer" aria-busy={m.status === 'running'}>
      {m.content ? <Markdown text={m.content} /> : m.status === 'running' && (m.queued ? <p className="waiting" role="status">{t('answer.queued')}</p> : <Waiting />)}
      {text && <p className={m.status === 'failed' ? 'note failed' : 'note'}>{text}</p>}
      {m.status !== 'running' && (
        <footer>
          {m.content && <CopyButton label={t('answer.copy')} text={() => m.content} />}
          {onRegenerate && <button type="button" className="quiet" onClick={onRegenerate}>{t('answer.regenerate')}</button>}
          {m.model && <span className="model">{m.model}</span>}
        </footer>
      )}
    </article>
  )
}

export function Conversation({ messages, onRegenerate }: { messages: Message[]; onRegenerate?: (id: string) => void }) {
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
        {messages.map((m, i) =>
          m.role === 'user' ? (
            <h2 key={m.id} className={m.content.length > 160 ? 'question long' : 'question'}>{m.content}</h2>
          ) : (
            <Answer key={m.id} message={m} onRegenerate={onRegenerate && i === messages.length - 1 ? () => onRegenerate(m.id) : undefined} />
          ),
        )}
      </div>
    </div>
  )
}
