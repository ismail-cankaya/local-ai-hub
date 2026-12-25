import { useEffect, useState } from 'react'
import { api, codeOf, type Update } from './api'
import { errorText, formatSize, locale, t } from './i18n'

const time = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' })

export function UpdatesPage() {
  const [update, setUpdate] = useState<Update | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  const act = async (action: () => Promise<Update>) => {
    setFailure(null)
    setBusy(true)
    try {
      setUpdate(await action())
    } catch (e) {
      setFailure(codeOf(e))
    }
    setBusy(false)
  }
  useEffect(() => void act(api.update), [])

  // Sürüm değişirken servis kısa süre cevap vermez; sonra yeni arayüz için sayfa baştan yüklenir.
  const phase = update?.phase
  const version = update?.version
  useEffect(() => {
    if (!phase) return
    const timer = setInterval(() => void api.update().then((u) => (u.version !== version ? location.reload() : setUpdate(u)), () => undefined), 1500)
    return () => clearInterval(timer)
  }, [phase, version])

  return (
    <main className="page">
      <div className="column">
        <h1>{t('update.title')}</h1>
        <p className="lead">{t('update.lead')}</p>
        {(failure ?? update?.errorCode) && <p className="warning" role="alert">{errorText((failure ?? update?.errorCode)!)}</p>}
        {update && (
          <>
            <p>{t('update.current', { version: update.version })}</p>
            {update.failed && <p className="warning">{t('update.failed', { version: update.failed.version, at: time.format(update.failed.at) })}</p>}
            {!update.enabled ? <p>{t('update.off')}</p> : update.phase ? (
              <p role="status">{update.phase === 'downloading' ? t('update.downloading', { done: formatSize(update.done), total: formatSize(update.total) }) : t(`update.${update.phase}`)}</p>
            ) : update.latest ? (
              <>
                <p>{t('update.found', { version: update.latest })}</p>
                <button type="button" className="send" disabled={busy} onClick={() => void act(api.installUpdate)}>{t('update.install')}</button>
              </>
            ) : (
              <>
                {update.checked && <p role="status">{t('update.latest')}</p>}
                <button type="button" className="send" disabled={busy} onClick={() => void act(api.checkUpdate)}>{t('update.check')}</button>
              </>
            )}
          </>
        )}
      </div>
    </main>
  )
}
