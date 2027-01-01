import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, codeOf, type Change, type Model, type Workspace, type WorkspaceEnv, type WorkspaceState } from './api'
import { follow, navigate } from './hooks'
import { errorText, t } from './i18n'

const languages = ['python', 'node', 'go', 'php'] as const

function useAttempt() {
  const [failure, setFailure] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const attempt = async (work: () => Promise<unknown>) => {
    setFailure(null)
    setBusy(true)
    try {
      await work()
    } catch (e) {
      setFailure(codeOf(e))
    } finally {
      setBusy(false)
    }
  }
  return { failure, busy, attempt }
}

/** Testlerin çalıştığı kapalı Linux ortamının durumu ve kurulumu. */
function Environment({ env, onInstall }: { env: WorkspaceEnv; onInstall: (languages: string[]) => void }) {
  const [chosen, setChosen] = useState<string[]>([])
  const left = languages.filter((l) => !env.languages.includes(l))
  return (
    <section>
      <h2>{t('code.env')}</h2>
      <p role="status">{t(`code.env.${env.status}`)}{env.languages.length > 0 && ` ${t('code.env.has', { list: env.languages.map((l) => t(`code.lang.${l as (typeof languages)[number]}`)).join(', ') })}`}</p>
      {env.error && <pre className="output">{env.error}</pre>}
      {env.status !== 'no_wsl' && env.status !== 'installing' && (left.length > 0 || env.status !== 'ready') && (
        <>
          <div className="days">
            {left.map((l) => <label key={l} className="toggle"><input type="checkbox" checked={chosen.includes(l)} onChange={(e) => setChosen(e.target.checked ? [...chosen, l] : chosen.filter((x) => x !== l))} />{t(`code.lang.${l}`)}</label>)}
          </div>
          <div className="buttons"><button type="button" className="quiet" disabled={env.status === 'ready' && chosen.length === 0} onClick={() => { onInstall(chosen); setChosen([]) }}>{t(env.status === 'ready' ? 'code.env.add' : 'code.env.install')}</button></div>
        </>
      )}
    </section>
  )
}

/** Proje klasörü seçip kopyasında çalışacak sohbeti açar. */
export function CodePage({ local, models, model, onModel, onStarted }: { local: boolean; models: Model[] | null; model: string; onModel: (name: string) => void; onStarted: () => Promise<void> }) {
  const [data, setData] = useState<{ workspaces: Workspace[]; env: WorkspaceEnv } | null>(null)
  const [folder, setFolder] = useState('')
  const [setup, setSetup] = useState('')
  const [test, setTest] = useState('')
  const { failure, busy, attempt } = useAttempt()
  const load = useCallback(async () => setData(await api.workspaces()), [])
  useEffect(() => {
    if (local) void load().catch(() => undefined)
  }, [load, local])
  const installing = data?.env.status === 'installing'
  useEffect(() => {
    if (!installing) return
    const timer = setInterval(() => void load().catch(() => undefined), 2000)
    return () => clearInterval(timer)
  }, [installing, load])
  const start = (e: FormEvent) => {
    e.preventDefault()
    void attempt(async () => {
      const w = await api.createWorkspace({ folder: folder.trim().replace(/^"(.*)"$/, '$1'), model, setup, test })
      void onStarted()
      navigate(`/chats/${w.chatId}`)
    })
  }
  const tools = models?.find((m) => m.name === model)?.tools
  return (
    <main className="page">
      <div className="column">
        <h1>{t('code.title')}</h1>
        <p className="lead">{t('code.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        {!local ? <p>{t('code.localOnly')}</p> : (
          <>
            <form className="fields" onSubmit={start}>
              <label>{t('code.folder')}<input value={folder} placeholder={t('code.folderHint')} onChange={(e) => setFolder(e.target.value)} /></label>
              <p className="help">{t('code.skips')}</p>
              <label>{t('composer.model')}
                <select value={model} onChange={(e) => onModel(e.target.value)}>{models?.map((m) => <option key={m.name}>{m.name}</option>)}</select>
              </label>
              {models && !tools && <p className="help">{t('code.noTools')}</p>}
              <label>{t('code.test')}<input value={test} placeholder={t('code.testHint')} onChange={(e) => setTest(e.target.value)} /></label>
              <label>{t('code.setup')}<input value={setup} placeholder={t('code.setupHint')} onChange={(e) => setSetup(e.target.value)} /></label>
              <p className="help">{t('code.commandsHelp')}</p>
              <div className="buttons"><button type="submit" className="send" disabled={busy || !folder.trim() || !tools}>{t(busy ? 'code.copying' : 'code.start')}</button></div>
            </form>
            {data && <Environment env={data.env} onInstall={(l) => void attempt(async () => { await api.installWorkspaceEnv(l); await load() })} />}
            {data && data.workspaces.length > 0 && (
              <>
                <h2>{t('code.list')}</h2>
                <ul className="devices">
                  {data.workspaces.map((w) => <li key={w.id}><a href={`/chats/${w.chatId}`} onClick={follow}>{w.title}</a><p className="help">{w.folder}</p></li>)}
                </ul>
              </>
            )}
          </>
        )}
      </div>
    </main>
  )
}

function Diff({ change: c }: { change: Change }) {
  if (c.binary) return <p className="help">{t('code.binary')}</p>
  return (
    <pre className="diff">
      {c.lines?.map((l, i) => l.op === '@' ? <span key={i} className="gap">{'…\n'}</span> : <span key={i} className={l.op === '+' ? 'add' : l.op === '-' ? 'del' : undefined}>{`${l.op}${l.text}\n`}</span>)}
    </pre>
  )
}

/** Modelin kopyada yaptığı değişiklikler; asıl klasöre yalnızca buradan yazılır. */
export function WorkspaceCard({ id, version }: { id: string; version: unknown }) {
  const [state, setState] = useState<{ workspace: WorkspaceState; env: WorkspaceEnv } | null>(null)
  const [left, setLeft] = useState<string[]>([]) // işareti kaldırılanlar
  const [commands, setCommands] = useState<{ setup: string; test: string } | null>(null)
  const [written, setWritten] = useState(0)
  const [taken, setTaken] = useState(0)
  const { failure, busy, attempt } = useAttempt()
  const load = useCallback(async () => setState(await api.workspace(id)), [id])
  useEffect(() => void load().catch(() => undefined), [load, version])
  const preparing = state?.workspace.setupState.status === 'running'
  useEffect(() => {
    if (!preparing) return
    const timer = setInterval(() => void load().catch(() => undefined), 2000)
    return () => clearInterval(timer)
  }, [preparing, load])
  if (!state) return null
  const { workspace: w, env } = state
  const picked = w.changes.filter((c) => !left.includes(c.path))
  return (
    <section className={w.changes.length > 0 ? 'job asking' : 'job'} aria-label={t('code.changes')}>
      <h3>{w.changes.length > 0 ? t('code.waiting', { n: w.changes.length }) : t('code.none')}</h3>
      <p className="help">{t('code.where', { folder: w.folder })}{w.skipped > 0 && ` ${t('code.skipped', { n: w.skipped })}`}</p>
      {!!w.behind && (
        <div className="buttons">
          <p>{t('code.behind', { n: w.behind })}</p>
          <button type="button" className="quiet" disabled={busy} onClick={() => void attempt(async () => { setTaken((await api.refreshWorkspace(id)).behind); await load() })}>{t('code.refresh')}</button>
        </div>
      )}
      {!w.behind && taken > 0 && <p role="status">{t('code.refreshed', { n: taken })}</p>}
      {!!w.clashes?.length && <p className="note">{t('code.clash', { files: w.clashes.join(', ') })}</p>}
      {w.changes.map((c) => (
        <div key={c.path} className="change">
          <input type="checkbox" aria-label={t('code.pick', { path: c.path })} checked={!left.includes(c.path)} onChange={(e) => setLeft(e.target.checked ? left.filter((p) => p !== c.path) : [...left, c.path])} />
          <details open={w.changes.length === 1}>
            <summary><strong>{c.path}</strong> {t(`code.${c.kind}`)} {!c.binary && <em>+{c.added} −{c.removed}</em>}</summary>
            <Diff change={c} />
          </details>
        </div>
      ))}
      {written > 0 && w.changes.length === 0 && <p role="status">{t('code.written', { n: written })}</p>}
      {failure && <p className="note failed" role="alert">{errorText(failure)}</p>}
      {w.changes.length > 0 && (
        <div className="buttons">
          <button type="button" className="send" disabled={busy || picked.length === 0} onClick={() => void attempt(async () => {
            try {
              await api.applyWorkspace(id, picked.map(({ path, hash }) => ({ path, hash })))
              setWritten(picked.length)
            } finally {
              await load()
            }
          })}>{t('code.apply', { n: picked.length })}</button>
          <button type="button" className="quiet" disabled={busy || picked.length === 0} onClick={() => void attempt(async () => { await api.discardWorkspace(id, picked.map((c) => c.path)); await load() })}>{t('code.discard')}</button>
        </div>
      )}
      <details className="commands">
        <summary>{t('code.commands')}</summary>
        {w.test && env.status !== 'ready' && <p className="note failed">{t('code.noEnv')} <a href="/code" onClick={follow}>{t('code.env')}</a></p>}
        <form className="fields" onSubmit={(e) => { e.preventDefault(); if (commands) void attempt(async () => { await api.setWorkspaceCommands(id, commands); setCommands(null); await load() }) }}>
          <label>{t('code.test')}<input value={(commands ?? w).test} placeholder={t('code.testHint')} onChange={(e) => setCommands({ ...(commands ?? { setup: w.setup, test: w.test }), test: e.target.value })} /></label>
          <label>{t('code.setup')}<input value={(commands ?? w).setup} placeholder={t('code.setupHint')} onChange={(e) => setCommands({ ...(commands ?? { setup: w.setup, test: w.test }), setup: e.target.value })} /></label>
          <div className="buttons">
            {commands && <button type="submit" className="send" disabled={busy}>{t('code.save')}</button>}
            {!commands && w.setup && env.status === 'ready' && <button type="button" className="quiet" disabled={busy || preparing} onClick={() => void attempt(async () => { await api.prepareWorkspace(id); await load() })}>{t(preparing ? 'code.preparing' : 'code.prepare')}</button>}
          </div>
        </form>
        <p className="help">{t('code.prepareHelp')}</p>
        {(w.setupState.status === 'done' || w.setupState.status === 'failed') && <p className={w.setupState.status === 'failed' ? 'note failed' : 'help'} role="status">{t(`code.setup.${w.setupState.status}`)}</p>}
        {w.setupState.output && <pre className="output">{w.setupState.output}</pre>}
      </details>
    </section>
  )
}
