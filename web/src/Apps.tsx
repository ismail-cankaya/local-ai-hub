import { useEffect, useState, type FormEvent } from 'react'
import { api, codeOf, type App, type AppCall, type Apps, type Collection, type Model } from './api'
import { errorText, locale, t, textOr } from './i18n'
import { CopyButton } from './Markdown'

const time = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' })

/** Yerel modeli kullanan uygulamalar ve anahtarları; yalnızca bilgisayarın ekranında açılır. */
export function AppsPage({ models }: { models: Model[] | null }) {
  const [state, setState] = useState<Apps | null>(null)
  const [pools, setPools] = useState<Collection[]>([])
  const [editing, setEditing] = useState<App | 'new' | null>(null)
  const [fresh, setFresh] = useState<string | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const attempt = async (work: () => Promise<Apps>) => {
    setFailure(null)
    try {
      const next = await work()
      setState(next)
      setFresh(next.token ?? null)
      return true
    } catch (e) {
      setFailure(codeOf(e))
      return false
    }
  }
  useEffect(() => {
    void attempt(api.apps)
    api.collections().then(setPools, () => {})
  }, [])
  const local = `http://127.0.0.1:${state?.port ?? 7410}`
  const roots = [local, ...(state?.host ? [`https://${state.host}`] : [])]
  return (
    <main className="page">
      <div className="column">
        <h1>{t('apps.title')}</h1>
        <p className="lead">{t('apps.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        {fresh && (
          <section aria-label={t('apps.key')}>
            <h2>{t('apps.key')}</h2>
            <p>{t('apps.keyOnce')}</p>
            <pre className="command">{fresh}</pre>
            <CopyButton label={t('apps.copyKey')} text={() => fresh} />
          </section>
        )}
        {state?.apps.length === 0 && <p>{t('apps.none')}</p>}
        {state && state.apps.length > 0 && (
          <ul className="devices">
            {state.apps.map((a) => <Row key={a.id} app={a} pools={pools} onEdit={() => setEditing(a)} onDelete={() => void attempt(() => api.deleteApp(a.id))} />)}
          </ul>
        )}
        {editing ? (
          <AppForm key={editing === 'new' ? 'new' : editing.id} app={editing === 'new' ? null : editing} models={models ?? []} pools={pools} onCancel={() => setEditing(null)}
            onSave={async (a) => { if (await attempt(() => api.saveApp(a))) setEditing(null) }} />
        ) : <div className="buttons"><button type="button" className="send" onClick={() => setEditing('new')}>{t('apps.add')}</button></div>}
        <h2>{t('apps.how')}</h2>
        <p>{t('apps.howBody')}</p>
        {roots.map((root) => <pre key={root} className="command">{`OPENAI_BASE_URL=${root}/v1\nOPENAI_API_KEY=${t('apps.yourKey')}`}</pre>)}
        <p>{t('apps.howMcp')}</p>
        {roots.map((root) => <pre key={root} className="command">{`${root}/mcp`}</pre>)}
        <p className="help">{t('apps.howDocker')}</p>
      </div>
    </main>
  )
}

function Row({ app: a, pools, onEdit, onDelete }: { app: App; pools: Collection[]; onEdit: () => void; onDelete: () => void }) {
  const [asking, setAsking] = useState(false)
  const [calls, setCalls] = useState<AppCall[] | null>(null)
  const shown = pools.filter((p) => a.pools.includes(p.id)).map((p) => p.name)
  return (
    <li>
      <div className="row"><h3>{a.name}</h3><span>{a.lastUsedAt ? time.format(a.lastUsedAt) : t('apps.unused')}</span></div>
      <p className="help">
        {[
          a.dailyLimit ? t('apps.usedOf', { used: a.today, limit: a.dailyLimit }) : t('apps.used', { used: a.today }),
          t('apps.month', { tokens: a.tokens.toLocaleString(locale), failed: a.failed }),
          a.models.length ? t('users.only', { models: a.models.join(', ') }) : '',
          shown.length ? t('apps.opened', { pools: shown.join(', ') }) : '',
        ].filter(Boolean).join(' ')}
      </p>
      {asking ? (
        <div className="confirm">
          <p>{t('apps.revokeConfirm', { name: a.name })}</p>
          <button type="button" className="stop" onClick={onDelete}>{t('apps.revokeNow')}</button>
          <button type="button" className="quiet" onClick={() => setAsking(false)}>{t('models.keep')}</button>
        </div>
      ) : (
        <div className="actions">
          <button type="button" className="quiet" onClick={onEdit}>{t('users.edit')}</button>
          <button type="button" className="quiet" aria-expanded={calls !== null} onClick={() => (calls ? setCalls(null) : void api.appCalls(a.id).then(setCalls, () => setCalls([])))}>{t(calls ? 'apps.hideCalls' : 'apps.calls')}</button>
          <button type="button" className="quiet danger" onClick={() => setAsking(true)}>{t('apps.revoke')}</button>
        </div>
      )}
      {calls?.length === 0 && <p className="help">{t('apps.noCalls')}</p>}
      {calls && calls.length > 0 && (
        <ul className="items">
          {calls.map((c, i) => (
            <li key={i}>
              <span>{time.format(c.createdAt)}</span><span>{textOr(`apps.kind.${c.kind}`, c.kind)}</span><span>{c.model}</span>
              <span>{c.errorCode ? t('apps.failed', { code: c.errorCode }) : t('apps.cost', { tokens: c.promptTokens + c.outputTokens, seconds: (c.durationMs / 1000).toLocaleString(locale, { maximumFractionDigits: 1 }) })}</span>
            </li>
          ))}
        </ul>
      )}
    </li>
  )
}

function Picks({ legend, options, value, onChange }: { legend: string; options: { id: string; name: string }[]; value: string[]; onChange: (v: string[]) => void }) {
  if (options.length === 0) return null
  return (
    <fieldset>
      <legend>{legend}</legend>
      {options.map((o) => <label key={o.id} className="check"><input type="checkbox" checked={value.includes(o.id)} onChange={(e) => onChange(e.target.checked ? [...value, o.id] : value.filter((x) => x !== o.id))} />{o.name}</label>)}
    </fieldset>
  )
}

function AppForm({ app, models, pools, onSave, onCancel }: { app: App | null; models: Model[]; pools: Collection[]; onSave: (a: Parameters<typeof api.saveApp>[0]) => Promise<void>; onCancel: () => void }) {
  const [name, setName] = useState(app?.name ?? '')
  const [limit, setLimit] = useState(String(app?.dailyLimit ?? 0))
  const [only, setOnly] = useState(app?.models ?? [])
  // Silinmiş havuz gönderilmez; yoksa kaydetme hata verirdi.
  const [open, setOpen] = useState((app?.pools ?? []).filter((id) => pools.some((p) => p.id === id)))
  const submit = (e: FormEvent) => {
    e.preventDefault()
    void onSave({ ...(app && { id: app.id }), name: name.trim(), dailyLimit: Number(limit), models: only, pools: open })
  }
  return (
    <form className="fields" onSubmit={submit}>
      <h2>{app ? app.name : t('apps.add')}</h2>
      <label>{t('users.name')}<input value={name} maxLength={60} autoFocus onChange={(e) => setName(e.target.value)} /></label>
      <label>{t('apps.limit')}<input type="number" min={0} value={limit} onChange={(e) => setLimit(e.target.value)} /></label>
      <Picks legend={t('users.models')} options={models.map((m) => ({ id: m.name, name: m.name }))} value={only} onChange={setOnly} />
      <Picks legend={t('apps.pools')} options={pools} value={open} onChange={setOpen} />
      <div className="buttons">
        <button type="submit" className="send" disabled={!name.trim()}>{t('form.save')}</button>
        <button type="button" className="quiet" onClick={onCancel}>{t('models.keep')}</button>
      </div>
    </form>
  )
}
