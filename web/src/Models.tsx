import { useState } from 'react'
import { api, codeOf, type Download, type Model } from './api'
import { useDownloads } from './hooks'
import { errorText, formatSize, t } from './i18n'

interface Props {
  models: Model[] | null
  model: string
  onModel: (name: string) => void
  onChanged: () => void
  problem: string | null
}

export function ModelsPage({ models, model, onModel, onChanged, problem }: Props) {
  const { downloads, setDownloads, active } = useDownloads(onChanged)
  const [name, setName] = useState('')
  const [failure, setFailure] = useState<string | null>(null)

  const attempt = async (action: () => Promise<void>) => {
    setFailure(null)
    try {
      await action()
    } catch (e) {
      setFailure(codeOf(e))
    }
  }
  const download = (target: string) =>
    attempt(async () => {
      setDownloads(await api.download(target))
      setName('')
    })
  const warning = problem ?? failure

  return (
    <main className="page">
      <div className="column">
        <h1>{t('models.title')}</h1>
        {warning && <p className="warning" role="alert">{errorText(warning)}</p>}
        {models && models.length > 0 && (
          <>
            <p className="lead">{t('models.usage', { size: formatSize(models.reduce((n, m) => n + m.sizeBytes, 0)) })}</p>
            <ul className="models">
              {models.map((m) => (
                <ModelRow
                  key={m.name}
                  model={m}
                  isDefault={m.name === model}
                  onDefault={() => onModel(m.name)}
                  onDelete={() => attempt(async () => { await api.deleteModel(m.name); onChanged() })}
                />
              ))}
            </ul>
          </>
        )}
        <section>
          <h2>{t('download.title')}</h2>
          <form className="download" onSubmit={(e) => { e.preventDefault(); void download(name.trim()) }}>
            <input aria-label={t('download.name')} aria-describedby="download-help" value={name} spellCheck={false} autoCapitalize="none" onChange={(e) => setName(e.target.value)} />
            <button type="submit" className="send" disabled={!name.trim() || active || problem !== null}>{t('download.start')}</button>
          </form>
          <p id="download-help" className="help">{t('download.help')}</p>
          {downloads.map((d) => (
            <DownloadRow
              key={d.name}
              download={d}
              onStop={() => attempt(async () => setDownloads(await api.cancelDownload(d.name)))}
              onResume={() => download(d.name)}
            />
          ))}
        </section>
      </div>
    </main>
  )
}

function ModelRow({ model: m, isDefault, onDefault, onDelete }: { model: Model; isDefault: boolean; onDefault: () => void; onDelete: () => void }) {
  const [asking, setAsking] = useState(false)
  return (
    <li>
      <div className="row">
        <h3>{m.name}</h3>
        <span>{formatSize(m.sizeBytes)}</span>
      </div>
      {asking ? (
        <div className="confirm">
          <p>{t('models.confirm')}</p>
          <button type="button" className="stop" onClick={() => { setAsking(false); onDelete() }}>{t('models.confirmDelete')}</button>
          <button type="button" className="quiet" onClick={() => setAsking(false)}>{t('models.keep')}</button>
        </div>
      ) : (
        <div className="actions">
          {isDefault ? <strong>{t('models.default')}</strong> : <button type="button" className="quiet" onClick={onDefault}>{t('models.makeDefault')}</button>}
          <button type="button" className="quiet" onClick={() => setAsking(true)}>{t('models.delete')}</button>
        </div>
      )}
    </li>
  )
}

function DownloadRow({ download: d, onStop, onResume }: { download: Download; onStop: () => void; onResume: () => void }) {
  const running = d.status === 'running'
  const text = running
    ? d.total ? t('download.progress', { done: formatSize(d.completed), total: formatSize(d.total) }) : t('download.preparing')
    : d.status === 'failed' ? errorText(d.errorCode ?? 'unknown') : t(d.status === 'complete' ? 'download.complete' : 'download.cancelled')
  return (
    <div className="progress">
      <div className="row">
        <h3>{d.name}</h3>
        <span>{text}</span>
      </div>
      {running && <progress aria-label={d.name} value={d.total ? d.completed / d.total : undefined} />}
      {running && <button type="button" className="quiet" onClick={onStop}>{t('download.stop')}</button>}
      {(d.status === 'cancelled' || d.status === 'failed') && <button type="button" className="quiet" onClick={onResume}>{t('download.resume')}</button>}
    </div>
  )
}
