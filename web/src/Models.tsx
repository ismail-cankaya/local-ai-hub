import { useState } from 'react'
import { api, codeOf, fitOf, type Download, type Model, type ModelContext, type Resources } from './api'
import { catalog } from './catalog'
import { useDownloads, useResources } from './hooks'
import { errorText, formatSize, locale, t } from './i18n'

interface Props {
  models: Model[] | null
  model: string
  onModel: (name: string) => void
  onChanged: () => void
  problem: string | null
}

export function ModelsPage({ models, model, onModel, onChanged, problem }: Props) {
  const { downloads, setDownloads, active } = useDownloads(onChanged)
  const { resources, refresh: refreshResources } = useResources()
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
  const [loading, setLoading] = useState<string | null>(null)
  const load = async (target: string) => {
    setLoading(target)
    await attempt(async () => { await api.loadModel(target) })
    await refreshResources()
    setLoading(null)
  }
  const warning = problem ?? failure
  // Kurulu ya da aşağıda satırı olan model yeniden önerilmez.
  const suggested = models ? catalog.filter((c) => !models.some((m) => m.name === c.name) && !downloads.some((d) => d.name === c.name)) : []

  return (
    <main className="page">
      <div className="column">
        <h1>{t('models.title')}</h1>
        {warning && <p className="warning" role="alert">{errorText(warning)}</p>}
        {resources && <Hardware resources={resources} />}
        {resources && resources.loaded.length > 0 && (
          <button type="button" className="release" onClick={() => attempt(async () => { await api.releaseGpu(); await refreshResources() })}>
            {t('models.release')}
          </button>
        )}
        {models && models.length > 0 && (
          <>
            <p className="lead">{t('models.usage', { size: formatSize(models.reduce((n, m) => n + m.sizeBytes, 0)) })}</p>
            <ul className="models">
              {models.map((m) => (
                <ModelRow
                  key={m.name}
                  model={m}
                  limits={resources?.limits}
                  loaded={resources?.loaded.find((l) => l.name === m.name)}
                  loading={loading === m.name}
                  onLoad={loading ? undefined : () => void load(m.name)}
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
              limits={resources?.limits}
              onStop={() => attempt(async () => setDownloads(await api.cancelDownload(d.name)))}
              onResume={() => download(d.name)}
            />
          ))}
          {suggested.length > 0 && <h3 className="group">{t('catalog.title')}</h3>}
          <ul className="models">
            {suggested.map((c) => (
              <li key={c.name}>
                <div className="row"><h3>{c.name}</h3><span>{formatSize(c.sizeBytes)}</span></div>
                <p className="fit">{t(c.use)}</p>
                <FitNote size={c.sizeBytes} limits={resources?.limits} />
                <div className="actions">
                  <button type="button" className="quiet" aria-label={t('catalog.download', { name: c.name })} disabled={active || problem !== null} onClick={() => void download(c.name)}>{t('download.start')}</button>
                </div>
              </li>
            ))}
          </ul>
        </section>
      </div>
    </main>
  )
}

function Hardware({ resources: r }: { resources: Resources }) {
  const free = (part: { free: number; total: number }) => t('hardware.free', { free: formatSize(part.free), total: formatSize(part.total) })
  return (
    <>
      <dl className="hardware">
        <div>
          <dt>{r.gpus[0]?.name ?? t('hardware.gpu')}</dt>
          <dd>{r.gpus[0] ? free({ free: r.gpus[0].total - r.gpus[0].used, total: r.gpus[0].total }) : t('hardware.none')}</dd>
        </div>
        <div><dt>{t('hardware.memory')}</dt><dd>{free(r.memory)}</dd></div>
        <div><dt>{t('hardware.disk')}</dt><dd>{free(r.disk)}</dd></div>
      </dl>
      {r.onBattery && <p className="caution">{t('hardware.battery')}</p>}
    </>
  )
}

function FitNote({ size, limits }: { size: number; limits?: Resources['limits'] }) {
  if (!limits || !size) return null
  const fit = fitOf(size, limits)
  return <p className={`fit ${fit}`}>{t(`fit.${fit}`)}</p>
}

/** Modelin tek seferde okuyabildiği metnin uzunluğu; açılınca okunur. */
function ContextLength({ model, limits }: { model: Model; limits?: Resources['limits'] }) {
  const [state, setState] = useState<ModelContext | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const attempt = (work: () => Promise<ModelContext>) => {
    setFailure(null)
    work().then(setState, (e: unknown) => setFailure(codeOf(e)))
  }
  const extra = state?.choices.find((c) => c.tokens === state.tokens)?.extra ?? 0
  return (
    <details className="context" onToggle={(e) => { if (e.currentTarget.open && !state) attempt(() => api.modelContext(model.name)) }}>
      <summary>{t('context.title')}</summary>
      {failure && <p className="note failed" role="alert">{errorText(failure)}</p>}
      {state && (
        <>
          <label>{t('context.label')}
            <select value={state.tokens} onChange={(e) => { const tokens = Number(e.target.value); attempt(async () => { await api.setModelContext(model.name, tokens); return { ...state, tokens } }) }}>
              {state.choices.map((c) => (
                <option key={c.tokens} value={c.tokens}>
                  {t('context.size', { tokens: c.tokens.toLocaleString(locale), pages: Math.round(c.tokens / 600) })}{c.tokens === state.usual ? ` (${t('context.usual')})` : c.extra > 0 ? ` (+${formatSize(c.extra)})` : ''}
                </option>
              ))}
            </select>
          </label>
          <FitNote size={model.sizeBytes + extra} limits={limits} />
          <p className="help">{t('context.help')}</p>
        </>
      )}
    </details>
  )
}

function ModelRow({ model: m, limits, loaded, loading, onLoad, isDefault, onDefault, onDelete }: { model: Model; limits?: Resources['limits']; loaded?: Resources['loaded'][number]; loading: boolean; onLoad?: () => void; isDefault: boolean; onDefault: () => void; onDelete: () => void }) {
  const [asking, setAsking] = useState(false)
  return (
    <li>
      <div className="row">
        <h3>{m.name}</h3>
        <span>{formatSize(m.sizeBytes)}</span>
      </div>
      {loaded ? (
        <p className="fit">{loaded.onGpu >= loaded.size ? t('models.loadedGpu') : t('models.loadedShared', { percent: String(Math.round((100 * loaded.onGpu) / loaded.size)) })}</p>
      ) : (
        <FitNote size={m.sizeBytes} limits={limits} />
      )}
      {!m.embedding && <ContextLength model={m} limits={limits} />}
      {asking ? (
        <div className="confirm">
          <p>{t('models.confirm')}</p>
          <button type="button" className="stop" onClick={() => { setAsking(false); onDelete() }}>{t('models.confirmDelete')}</button>
          <button type="button" className="quiet" onClick={() => setAsking(false)}>{t('models.keep')}</button>
        </div>
      ) : (
        <div className="actions">
          {isDefault ? <strong>{t('models.default')}</strong> : <button type="button" className="quiet" onClick={onDefault}>{t('models.makeDefault')}</button>}
          {loading ? <span role="status">{t('models.loading')}</span> : !loaded && onLoad && <button type="button" className="quiet" onClick={onLoad}>{t('models.load')}</button>}
          <button type="button" className="quiet" onClick={() => setAsking(true)}>{t('models.delete')}</button>
        </div>
      )}
    </li>
  )
}

function DownloadRow({ download: d, limits, onStop, onResume }: { download: Download; limits?: Resources['limits']; onStop: () => void; onResume: () => void }) {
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
      <FitNote size={d.total} limits={limits} />
      {running && <progress aria-label={d.name} value={d.total ? d.completed / d.total : undefined} />}
      {running && <button type="button" className="quiet" onClick={onStop}>{t('download.stop')}</button>}
      {(d.status === 'cancelled' || d.status === 'failed') && <button type="button" className="quiet" onClick={onResume}>{t('download.resume')}</button>}
    </div>
  )
}
