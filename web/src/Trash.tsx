import { useCallback, useEffect, useState } from 'react'
import { api, codeOf, type Chat } from './api'
import { errorText, t } from './i18n'

export function TrashPage({ onChanged }: { onChanged: () => void }) {
  const [chats, setChats] = useState<Chat[] | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const [asking, setAsking] = useState<string | null>(null)
  const run = useCallback(async (action?: () => Promise<unknown>) => {
    setFailure(null)
    setAsking(null)
    try {
      await action?.()
      setChats(await api.trash())
      if (action) onChanged()
    } catch (e) {
      setFailure(codeOf(e))
    }
  }, [onChanged])
  useEffect(() => void run(), [run])
  return (
    <main className="page">
      <div className="column">
        <h1>{t('trash.title')}</h1>
        <p className="lead">{t('trash.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        {chats?.length === 0 && <p>{t('trash.empty')}</p>}
        <ul className="devices">
          {chats?.map((c) => (
            <li key={c.id}>
              <h3>{c.title}</h3>
              {asking === c.id ? (
                <div className="confirm">
                  <p>{t('trash.confirm')}</p>
                  <button type="button" className="stop" onClick={() => void run(() => api.deleteChat(c.id))}>{t('trash.deleteNow')}</button>
                  <button type="button" className="quiet" onClick={() => setAsking(null)}>{t('models.keep')}</button>
                </div>
              ) : (
                <div className="actions">
                  <button type="button" className="quiet" onClick={() => void run(() => api.restoreChat(c.id))}>{t('trash.restore')}</button>
                  <button type="button" className="quiet danger" onClick={() => setAsking(c.id)}>{t('trash.delete')}</button>
                </div>
              )}
            </li>
          ))}
        </ul>
      </div>
    </main>
  )
}
