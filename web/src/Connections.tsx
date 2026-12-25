import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, codeOf, type Connection, type ConnectionInput, type ConnectionTool } from './api'
import { BridgeCard } from './Bridge'
import { errorText, t } from './i18n'
import { parseSecrets, recipes, splitCommand, type Recipe } from './recipes'

type Run = (action: () => Promise<Connection[]>) => Promise<boolean>

/** MCP sunucuları ve araçları. Her araç kapalı başlar, tanımı değişince yeniden sorulur. */
export function ConnectionsPage() {
  const [list, setList] = useState<Connection[] | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const [adding, setAdding] = useState<Recipe | 'custom' | null>(null)
  const [busy, setBusy] = useState(false)
  const run = useCallback<Run>(async (action) => {
    setFailure(null)
    setBusy(true)
    try {
      setList(await action())
      return true
    } catch (e) {
      setFailure(codeOf(e))
      return false
    } finally {
      setBusy(false)
    }
  }, [])
  useEffect(() => void run(api.connections), [run])
  const save = async (input: ConnectionInput) => { if (await run(() => api.saveConnection(input))) setAdding(null) }
  return (
    <main className="page">
      <div className="column">
        <h1>{t('connections.title')}</h1>
        <p className="lead">{t('connections.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        {list?.map((c) => <Card key={c.id} connection={c} run={run} busy={busy} />)}
        <h2>{t('connections.add')}</h2>
        {adding === null ? (
          <ul className="devices">
            {recipes.map((r) => (
              <li key={r.id}>
                <strong>{t(r.name)}</strong>
                <p className="help">{t(r.about)}</p>
                <button type="button" className="quiet" onClick={() => setAdding(r)}>{t('connections.setup', { name: t(r.name) })}</button>
              </li>
            ))}
            <li>
              <strong>{t('connections.custom')}</strong>
              <p className="help">{t('connections.customAbout')}</p>
              <button type="button" className="quiet" onClick={() => setAdding('custom')}>{t('connections.setup', { name: t('connections.custom') })}</button>
            </li>
          </ul>
        ) : adding === 'custom' ? (
          <CustomForm busy={busy} onSave={save} onCancel={() => setAdding(null)} />
        ) : (
          <RecipeForm recipe={adding} busy={busy} onSave={save} onCancel={() => setAdding(null)} />
        )}
        <BridgeCard />
      </div>
    </main>
  )
}

function Buttons({ busy, ready, onCancel }: { busy: boolean; ready: boolean; onCancel: () => void }) {
  return (
    <>
      {busy && <p role="status" className="help">{t('connections.connecting')}</p>}
      <div className="buttons">
        <button type="submit" className="send" disabled={busy || !ready}>{t('connections.connect')}</button>
        <button type="button" className="quiet" disabled={busy} onClick={onCancel}>{t('models.keep')}</button>
      </div>
    </>
  )
}

interface FormProps {
  busy: boolean
  onSave: (input: ConnectionInput) => Promise<void>
  onCancel: () => void
}

function RecipeForm({ recipe, busy, onSave, onCancel }: FormProps & { recipe: Recipe }) {
  const [values, setValues] = useState(recipe.fields.map(() => ''))
  const built = recipe.build(values.map((v) => v.trim()))
  return (
    <form className="fields" onSubmit={(e) => { e.preventDefault(); void onSave({ name: t(recipe.name), ...built }) }}>
      <h3>{t(recipe.name)}</h3>
      {recipe.fields.map((f, i) => (
        <label key={f.label}>{t(f.label)}
          <input type={f.secret ? 'password' : 'text'} autoComplete="off" autoFocus={i === 0} placeholder={f.placeholder} value={values[i]} onChange={(e) => setValues(values.with(i, e.target.value))} />
        </label>
      ))}
      {built.command && <LocalNote command={[built.command, ...built.args!].join(' ')} />}
      <Buttons busy={busy} ready={values.every((v) => v.trim())} onCancel={onCancel} />
    </form>
  )
}

const LocalNote = ({ command }: { command: string }) => (
  <p className="help">{t('connections.localNote')} <code>{command}</code></p>
)

function CustomForm({ busy, onSave, onCancel }: FormProps) {
  const [name, setName] = useState('')
  const [remote, setRemote] = useState(false)
  const [target, setTarget] = useState('')
  const [secrets, setSecrets] = useState('')
  const parsed = parseSecrets(secrets)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const [command, ...args] = splitCommand(target)
    void onSave({ name: name.trim(), ...(remote ? { url: target.trim() } : { command, args }), secrets: parsed! })
  }
  return (
    <form className="fields" onSubmit={submit}>
      <label>{t('connections.name')}<input value={name} maxLength={60} autoFocus onChange={(e) => setName(e.target.value)} /></label>
      <fieldset className="choices">
        <legend>{t('connections.where')}</legend>
        <label><input type="radio" name="where" checked={!remote} onChange={() => setRemote(false)} />{t('connections.local')}</label>
        <label><input type="radio" name="where" checked={remote} onChange={() => setRemote(true)} />{t('connections.remote')}</label>
      </fieldset>
      <label>{t(remote ? 'connections.url' : 'connections.command')}
        <input value={target} placeholder={remote ? 'https://ornek.com/mcp' : 'npx -y paket-adi "C:\\Bir Klasör"'} onChange={(e) => setTarget(e.target.value)} />
      </label>
      <label>{t(remote ? 'connections.headers' : 'connections.env')}
        <textarea rows={2} spellCheck={false} value={secrets} placeholder={remote ? 'Authorization=Bearer …' : 'API_KEY=…'} onChange={(e) => setSecrets(e.target.value)} />
      </label>
      {!remote && <LocalNote command={target} />}
      <Buttons busy={busy} ready={Boolean(name.trim() && target.trim() && parsed)} onCancel={onCancel} />
    </form>
  )
}

function Card({ connection: c, run, busy }: { connection: Connection; run: Run; busy: boolean }) {
  const [removing, setRemoving] = useState(false)
  return (
    <section className="connection" aria-label={c.name}>
      <h2>{c.name}</h2>
      <p className="help"><code>{c.url ?? [c.command, ...(c.args ?? [])].join(' ')}</code></p>
      <label className="toggle"><input type="checkbox" checked={c.enabled} disabled={busy} onChange={(e) => void run(() => api.enableConnection(c.id, e.target.checked))} />{t('connections.enabled')}</label>
      {c.error && <><p className="note failed">{t('connections.failed')}</p><pre className="said">{c.error}</pre></>}
      {c.tools.some((x) => x.changed) && <p className="warning" role="alert">{t('connections.changed')}</p>}
      <ul className="devices">
        {c.tools.map((x) => <ToolRow key={x.name} tool={x} connection={c} run={run} busy={busy} />)}
      </ul>
      {!c.error && c.tools.length === 0 && <p className="help">{t('connections.noTools')}</p>}
      <div className="buttons">
        <button type="button" className="quiet" disabled={busy} onClick={() => void run(() => api.refreshConnection(c.id))}>{t('connections.refresh')}</button>
        {removing ? (
          <>
            <button type="button" className="quiet danger" disabled={busy} onClick={() => void run(() => api.deleteConnection(c.id))}>{t('connections.removeSure')}</button>
            <button type="button" className="quiet" onClick={() => setRemoving(false)}>{t('models.keep')}</button>
          </>
        ) : (
          <button type="button" className="quiet danger" onClick={() => setRemoving(true)}>{t('connections.remove')}</button>
        )}
      </div>
    </section>
  )
}

function ToolRow({ tool: x, connection: c, run, busy }: { tool: ConnectionTool; connection: Connection; run: Run; busy: boolean }) {
  return (
    <li>
      <label className="toggle"><input type="checkbox" checked={x.enabled} disabled={busy} onChange={(e) => void run(() => api.approveTool(c.id, x.name, e.target.checked ? x.fingerprint : ''))} />{x.name}</label>
      {x.changed && <p className="note failed">{t('connections.toolChanged')}</p>}
      <p className="help">{t(`level.${x.level}.rule`)}</p>
      <details><summary>{t('connections.definition')}</summary><pre className="said">{x.description}{'\n\n'}{JSON.stringify(x.parameters, null, 2)}</pre></details>
    </li>
  )
}
