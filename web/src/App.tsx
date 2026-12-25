import { useEffect, useState } from 'react'
import { api, codeOf } from './api'
import { Composer } from './Composer'
import { Conversation } from './Conversation'
import { navigate, useChats, useConversation, useHealth, useLiveSync, useModels, usePath, useSession } from './hooks'
import { BackupsPage } from './Backups'
import { ComparePage } from './Compare'
import { DevicesPage, PairPage } from './Devices'
import { errorText, t } from './i18n'
import { ModelsPage } from './Models'

/** Eşleşmemiş cihaz yalnızca eşleşme ekranını görür. */
export function App() {
  const { session, recheck } = useSession()
  if (session && !session.paired) return <PairPage onPaired={recheck} />
  return <Hub local={session?.local ?? false} />
}

function Hub({ local }: { local: boolean }) {
  const path = usePath()
  const chatId = /^\/chats\/([^/]+)$/.exec(path)?.[1] ?? null
  const onModels = path === '/models'
  const { health, problem } = useHealth()
  const { models, model, choose, refresh: refreshModels } = useModels(health !== null && problem === null)
  const { chats, refresh } = useChats()
  const { messages, error, runId, reload } = useConversation(chatId, problem !== 'network')
  const [failure, setFailure] = useState<string | null>(null)
  const [menu, setMenu] = useState(false)

  useEffect(() => {
    if (problem !== 'network') void refresh()
  }, [refresh, problem])
  useLiveSync(health !== null && problem !== 'network', (id) => {
    void refresh()
    if (id === null || id === chatId) void reload()
  })
  useEffect(() => setFailure(null), [path])

  const title = chats.find((c) => c.id === chatId)?.title
  useEffect(() => {
    document.title = title ? `${title} | ${t('app.name')}` : t('app.name')
  }, [title])

  const attempt = async (action: () => Promise<unknown>) => {
    setFailure(null)
    try {
      await action()
      return true
    } catch (e) {
      setFailure(codeOf(e))
      return false
    }
  }

  const send = (text: string) =>
    attempt(async () => {
      const id = chatId ?? (await api.createChat(model)).id
      await api.send(id, text, model)
      if (id === chatId) await reload()
      else navigate(`/chats/${id}`)
      void refresh()
    })

  const go = (path: string) => (e: React.MouseEvent) => {
    if (e.ctrlKey || e.metaKey || e.shiftKey) return
    e.preventDefault()
    navigate(path)
    setMenu(false)
  }

  const warning = problem ?? failure ?? (models?.length === 0 ? 'no_models' : null)
  const canSend = problem === null && model !== ''

  return (
    <div className="app">
      <button type="button" className="menu" aria-expanded={menu} onClick={() => setMenu(!menu)}>
        {t(menu ? 'nav.close' : 'nav.open')}
      </button>
      <nav className={menu ? 'side open' : 'side'} aria-label={t('nav.chats')}>
        <a className="new" href="/" onClick={go('/')}>{t('nav.new')}</a>
        {chats.length ? (
          <ul>
            {chats.map((c) => (
              <li key={c.id}>
                <a href={`/chats/${c.id}`} aria-current={c.id === chatId ? 'page' : undefined} onClick={go(`/chats/${c.id}`)}>{c.title}</a>
              </li>
            ))}
          </ul>
        ) : (
          <p className="none">{t('nav.empty')}</p>
        )}
        <a className="page" href="/models" aria-current={onModels ? 'page' : undefined} onClick={go('/models')}>{t('nav.models')}</a>
        <a className="page" href="/compare" aria-current={path === '/compare' ? 'page' : undefined} onClick={go('/compare')}>{t('nav.compare')}</a>
        {local && <a className="page" href="/devices" aria-current={path === '/devices' ? 'page' : undefined} onClick={go('/devices')}>{t('nav.devices')}</a>}
        {local && <a className="page" href="/backups" aria-current={path === '/backups' ? 'page' : undefined} onClick={go('/backups')}>{t('nav.backups')}</a>}
        <p className={problem ? 'engine down' : 'engine'}>
          {problem === 'network' ? t('service.down') : problem ? t('engine.down') : health ? t('engine.ok', { version: health.engine.version }) : t('engine.checking')}
        </p>
      </nav>
      {onModels ? (
        <ModelsPage models={models} model={model} onModel={choose} onChanged={refreshModels} problem={problem} />
      ) : path === '/compare' ? (
        <ComparePage models={models} problem={problem} />
      ) : path === '/devices' ? (
        <DevicesPage />
      ) : path === '/backups' ? (
        <BackupsPage />
      ) : (
      <main className={chatId ? 'chat' : 'home'}>
        {chatId === null ? (
          <header className="welcome">
            <h1>{t('home.title')}</h1>
            <p>{t('home.body')}</p>
          </header>
        ) : messages ? (
          <Conversation
            key={chatId}
            messages={messages}
            onRegenerate={canSend && !runId ? (id) => void attempt(async () => { await api.regenerate(chatId, id, model); await reload() }) : undefined}
          />
        ) : (
          <p className="state">{error === 'not_found' ? t('chat.missing') : error ? errorText(error) : t('chat.loading')}</p>
        )}
        {warning && <p className="warning" role="alert">{errorText(warning)}</p>}
        {(chatId === null || messages) && (
          <Composer
            key={chatId ?? 'new'}
            models={models}
            model={model}
            onModel={choose}
            canSend={canSend}
            running={runId !== undefined}
            onSend={send}
            onStop={() => runId && void attempt(() => api.cancel(runId))}
          />
        )}
      </main>
      )}
    </div>
  )
}
