import { useCallback, useEffect, useRef, useState } from 'react'
import { api, codeOf, type HelperId, type HelperKind, type Helpers } from './api'
import { errorText, formatSize, t } from './i18n'

/** Yardımcı program ve modellerin durumu; kurulum sürerken saniyede bir bakar. */
export function useHelpers(onChanged: () => void) {
  const [helpers, setHelpers] = useState<Helpers | null>(null)
  const active = helpers?.downloads.some((d) => d.status === 'running') ?? false
  const wasActive = useRef(false)
  useEffect(() => {
    if (wasActive.current && !active) onChanged()
    wasActive.current = active
  }, [active, onChanged])
  const load = useCallback(() => api.helpers().then(setHelpers, () => undefined), [])
  useEffect(() => {
    void load()
    if (!active) return
    const timer = setInterval(load, 1000)
    return () => clearInterval(timer)
  }, [active, load])
  return { helpers, setHelpers, active }
}

interface Props {
  kinds: HelperKind[]
  state: ReturnType<typeof useHelpers>
  /** Seçili model; seçim yapılamayan listede verilmez. */
  chosen?: string
  onChoose?: (id: HelperId) => void
  onChanged: () => void
}

export function HelperList({ kinds, state: { helpers, setHelpers, active }, chosen, onChoose, onChanged }: Props) {
  const [failure, setFailure] = useState<string | null>(null)
  const attempt = async (action: () => Promise<Helpers>) => {
    setFailure(null)
    try {
      setHelpers(await action())
      onChanged()
    } catch (e) {
      setFailure(codeOf(e))
    }
  }
  return (
    <>
      {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
      <ul className="models">
        {helpers?.items.filter((i) => kinds.includes(i.kind)).map((i) => {
          const name = t(`helper.${i.id}`)
          const d = helpers.downloads.find((x) => x.name === i.id)
          const running = d?.status === 'running'
          return (
            <li key={i.id}>
              <div className="row"><h3>{name}</h3><span>{running && d.total ? t('download.progress', { done: formatSize(d.completed), total: formatSize(d.total) }) : formatSize(i.sizeBytes)}</span></div>
              <p className="fit">{t(`helper.${i.id}.about`)}</p>
              {d?.status === 'failed' && <p className="caution">{errorText(d.errorCode ?? 'unknown')}</p>}
              {running && <progress aria-label={name} value={d.total ? d.completed / d.total : undefined} />}
              <div className="actions">
                {running ? (
                  <button type="button" className="quiet" onClick={() => attempt(() => api.cancelHelper(i.id))}>{t('download.stop')}</button>
                ) : i.installed ? (
                  <>
                    {onChoose && !i.kind.endsWith('-program') && (chosen === i.id ? <strong>{t('helper.chosen')}</strong> : <button type="button" className="quiet" aria-label={t('helper.chooseName', { name })} onClick={() => onChoose(i.id)}>{t('helper.choose')}</button>)}
                    <button type="button" className="quiet" aria-label={t('helper.removeName', { name })} onClick={() => attempt(() => api.removeHelper(i.id))}>{t('helper.remove')}</button>
                  </>
                ) : (
                  <button type="button" className="quiet" aria-label={t('catalog.download', { name })} disabled={active} onClick={() => attempt(() => api.installHelper(i.id))}>{t(d ? 'download.resume' : 'download.start')}</button>
                )}
              </div>
            </li>
          )
        })}
      </ul>
    </>
  )
}
