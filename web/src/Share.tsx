import { useEffect, useState } from 'react'
import { api, codeOf, type Share, type SharedChat } from './api'
import { errorText, locale, t } from './i18n'
import { Markdown } from './Markdown'

const day = new Intl.DateTimeFormat(locale, { dateStyle: 'medium' })

/** Sohbetin salt okunur kopyasını paylaşır ve açık paylaşımları gösterir. */
export function ShareControls({ chatId, attempt }: { chatId: string; attempt: (action: () => Promise<unknown>) => Promise<boolean> }) {
  const [shares, setShares] = useState<Share[]>([])
  const [days, setDays] = useState(7)
  const [link, setLink] = useState<{ address: string; reachable: boolean } | null>(null)
  const load = async () => setShares((await api.shares()).filter((s) => s.chatId === chatId))
  useEffect(() => void load().catch(() => undefined), [chatId]) // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <section className="fields">
      <h2>{t('share.title')}</h2>
      <p className="help">{t('share.help')}</p>
      <label>{t('share.days')}
        <select value={days} onChange={(e) => setDays(Number(e.target.value))}>
          {[1, 7, 30].map((n) => <option key={n} value={n}>{t('share.nDays', { n })}</option>)}
        </select>
      </label>
      <div className="buttons">
        <button type="button" className="quiet" onClick={() => void attempt(async () => {
          const made = await api.share(chatId, days)
          setLink({ address: made.url ?? location.origin + made.path, reachable: made.url !== undefined })
          await load()
        })}>{t('share.make')}</button>
      </div>
      {link && (
        <>
          <label>{t('share.link')}<input readOnly value={link.address} onFocus={(e) => e.target.select()} /></label>
          <p className="help">{t(link.reachable ? 'share.once' : 'share.localOnly')}</p>
        </>
      )}
      {shares.map((s) => (
        <p key={s.id} className="help">{t('share.open', { date: day.format(s.expiresAt) })} <button type="button" className="quiet" onClick={() => void attempt(async () => { await api.unshare(s.id); setLink(null); await load() })}>{t('share.stop')}</button></p>
      ))}
    </section>
  )
}

/** Paylaşılan adresi açan kişinin gördüğü tek sayfa; başka hiçbir şeye bağlanmaz. */
export function SharedPage({ token }: { token: string }) {
  const [chat, setChat] = useState<SharedChat | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  useEffect(() => void api.shared(token).then(setChat, (e) => setFailure(codeOf(e))), [token])
  if (failure) return <main className="pair"><h1>{t('share.missing')}</h1><p>{failure === 'not_found' ? t('share.missingBody') : errorText(failure)}</p></main>
  if (!chat) return null
  return (
    <main className="shared">
      <h1>{chat.title}</h1>
      <p className="help">{t('share.about', { date: day.format(chat.createdAt), until: day.format(chat.expiresAt) })}</p>
      {chat.messages.map((m, i) => m.role === 'user' ? <h2 key={i}>{m.content}</h2> : <Markdown key={i} text={m.content} />)}
    </main>
  )
}
