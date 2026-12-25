import { useEffect, useState } from 'react'
import { api, codeOf, type Backup } from './api'
import { errorText, locale, t } from './i18n'

const time = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' })
const megabytes = new Intl.NumberFormat(locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 })

export function BackupsPage() {
  const [data, setData] = useState<{ folder: string; backups: Backup[] } | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const [busy, setBusy] = useState<'creating' | 'restoring' | null>(null)
  const [asking, setAsking] = useState<string | null>(null)

  useEffect(() => {
    api.backups().then(setData, (e: unknown) => setFailure(codeOf(e)))
  }, [])

  // Servis yeniden açılıp cevap verince sayfa baştan yüklenir.
  const [waiting, setWaiting] = useState(false)
  useEffect(() => {
    if (!waiting) return
    const timer = setInterval(() => void api.health().then(() => location.reload(), () => undefined), 1500)
    return () => clearInterval(timer)
  }, [waiting])

  const create = async () => {
    setFailure(null)
    setBusy('creating')
    try {
      setData(await api.createBackup())
    } catch (e) {
      setFailure(codeOf(e))
    }
    setBusy(null)
  }
  const restore = async (name: string) => {
    setFailure(null)
    setAsking(null)
    setBusy('restoring')
    try {
      await api.restoreBackup(name)
      setWaiting(true)
    } catch (e) {
      setFailure(codeOf(e))
      setBusy(null)
    }
  }

  return (
    <main className="page">
      <div className="column">
        <h1>{t('backups.title')}</h1>
        <p className="lead">{t('backups.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        {busy === 'restoring' ? (
          <p role="status">{t('backups.restoring')}</p>
        ) : data && (
          <>
            <button type="button" className="send" disabled={busy !== null} onClick={() => void create()}>{t(busy ? 'backups.creating' : 'backups.create')}</button>
            {data.backups.length === 0 && <p>{t('backups.none')}</p>}
            <ul className="devices backups">
              {data.backups.map((b) => (
                <li key={b.name}>
                  <div className="row"><h3>{time.format(b.createdAt)}</h3><span>{megabytes.format(b.sizeBytes / 2 ** 20)} MB</span></div>
                  <p className="fit">{t(`backups.kind.${b.kind}`)}</p>
                  {asking === b.name ? (
                    <div className="confirm">
                      <p>{t('backups.confirm')}</p>
                      <button type="button" className="stop" onClick={() => void restore(b.name)}>{t('backups.confirmRestore')}</button>
                      <button type="button" className="quiet" onClick={() => setAsking(null)}>{t('models.keep')}</button>
                    </div>
                  ) : (
                    <div className="actions"><button type="button" className="quiet" onClick={() => setAsking(b.name)}>{t('backups.restore')}</button></div>
                  )}
                </li>
              ))}
            </ul>
            <p className="help">{t('backups.folder', { folder: data.folder })}</p>
          </>
        )}
      </div>
    </main>
  )
}
