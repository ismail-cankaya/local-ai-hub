import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, codeOf, type Artifact, type Person } from './api'
import { ArtifactPanel } from './Artifact'
import { Composer, type Added } from './Composer'
import { ConnectionsPage } from './Connections'
import { Conversation } from './Conversation'
import { navigate, useChats, useConversation, useHealth, useLibrary, useLiveSync, useModels, usePath, useSession } from './hooks'
import { toWav } from './audio'
import { AssistantsPage } from './Assistants'
import { BackupsPage } from './Backups'
import { ChatSettings } from './ChatSettings'
import { ComparePage } from './Compare'
import { DevicesPage, PairPage } from './Devices'
import { errorText, language, languages, setLanguage, t } from './i18n'
import { CodePage, WorkspaceCard } from './Code'
import { JobCard, JobsPage } from './Jobs'
import { FilePage } from './FilePage'
import { MAX_FILE_BYTES, shrink, toBase64 } from './image'
import { KnowledgePage } from './Knowledge'
import type { OpenArtifact } from './Markdown'
import { MemoryPage, Suggestion } from './Memory'
import { ModelsPage } from './Models'
import { PicturesPage } from './Pictures'
import { ProjectPage, ProjectsPage } from './Projects'
import { TalkBar, useTalk } from './TalkBar'
import { speakAnswer } from './speaker'
import { StudyPage, StudySetPage } from './Study'
import { SpeechPage } from './Speech'
import { SharedPage } from './Share'
import { ChatList } from './Sidebar'
import { ToolsPage } from './Tools'
import { TrashPage } from './Trash'
import { AppsPage } from './Apps'
import { UpdatesPage } from './Updates'
import { UsersPage } from './Users'
import { WebSearchPage } from './WebSearch'

/** Eşleşmemiş cihaz yalnızca eşleşme ekranını görür. */
export function App() {
  const shared = /^\/shared\/([A-Z2-7]+)$/.exec(usePath())?.[1]
  return shared ? <SharedPage token={shared} /> : <Known />
}

function Known() {
  const { session, recheck } = useSession()
  if (session?.expired) return <main className="pair"><h1>{t('users.expired')}</h1><p>{t('users.expiredBody')}</p></main>
  if (session && !session.paired) return <PairPage onPaired={recheck} />
  return <Hub local={session?.local ?? false} role={session?.user?.role ?? 'owner'} />
}

function Hub({ local, role }: { local: boolean; role: Person['role'] }) {
  const guest = role === 'guest'
  const path = usePath()
  const chatId = /^\/chats\/([^/]+)$/.exec(path)?.[1] ?? null
  const studyId = /^\/study\/([^/]+)$/.exec(path)?.[1]
  const noteId = /^\/study\/note\/([^/]+)$/.exec(path)?.[1]
  const fileId = /^\/files\/([^/]+)$/.exec(path)?.[1]
  const onModels = path === '/models'
  const { health, problem } = useHealth()
  const { models, installed, model, choose, refresh: refreshModels } = useModels(health !== null && problem === null)
  const { chats, folders, projects, memories, setMemories, refresh } = useChats()
  const onProject = projects?.find((p) => path === `/projects/${p.id}`)
  const { messages, job, workspaceId, error, runId, reload } = useConversation(chatId, problem !== 'network')
  const [failure, setFailure] = useState<string | null>(null)
  const [menu, setMenu] = useState(false)

  useEffect(() => {
    if (problem !== 'network') void refresh()
  }, [refresh, problem])
  const [version, setVersion] = useState(0)
  useLiveSync(health !== null && problem !== 'network', (id) => {
    setVersion((v) => v + 1)
    void refresh()
    if (id === null || id === chatId) void reload()
  })
  useEffect(() => setFailure(null), [path])

  const chat = chats.find((c) => c.id === chatId)
  const title = chat?.title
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

  const [assistantId, setAssistantId] = useState('')
  const [projectId, setProjectId] = useState('')
  const [memoryOff, setMemoryOff] = useState(false)
  const [collectionId, setCollectionId] = useState('')
  const { assistants, prompts, skills, collections, toolScores, canSearch, canDictate, canSpeak } = useLibrary(path, problem !== 'network')
  const assistant = assistants.find((a) => a.id === assistantId)

  const ask = async (chat: string | null, text: string, extra?: { editOf?: string; images?: string[]; files?: string[]; web?: boolean; tools?: boolean; spoken?: boolean }) => {
    // Asistanın ya da projenin modeli kurulu değilse seçili model kullanılır.
    const project = projects?.find((p) => p.id === projectId)
    const installedModel = (name?: string) => (models?.some((m) => m.name === name) ? name : undefined)
    const own = (chat === null && (installedModel(assistant?.model) ?? installedModel(project?.model))) || model
    const id = chat ?? (await api.createChat(own, { ...(assistant && { assistantId: assistant.id }), ...(collectionId && { collectionId }), ...(project && { projectId: project.id }), ...(memoryOff && { memoryOff }) })).id
    const { runId } = await api.send(id, text, own, extra)
    return { id, runId }
  }

  const send = (text: string, extra?: Parameters<typeof ask>[2]) =>
    attempt(async () => {
      const { id } = await ask(chatId, text, extra)
      if (id === chatId) await reload()
      else navigate(`/chats/${id}`)
      void refresh()
    })

  const { talk, startTalk, stopTalk } = useTalk({
    chatId,
    ask: (id, text) => ask(id, text, { spoken: true, ...(tools && toolWarning !== null && { tools }) }),
    onAsked: async (id) => {
      if (id === chatId) await reload()
      else navigate(`/chats/${id}`)
      void refresh()
    },
    onError: setFailure,
  })

  const [artifacts, setArtifacts] = useState<Artifact[]>([])
  const [artifactId, setArtifactId] = useState<string | null>(null)
  const loadArtifacts = useCallback(async (id: string) => setArtifacts(await api.artifacts(id)), [])
  useEffect(() => {
    setArtifacts([])
    setArtifactId(null)
    if (chatId) void loadArtifacts(chatId).catch(() => undefined)
  }, [chatId, loadArtifacts])
  // Araştırma bitince raporu başlıkta da görünsün.
  const reportId = job?.artifactId
  useEffect(() => {
    if (chatId && reportId) void loadArtifacts(chatId).catch(() => undefined)
  }, [chatId, reportId, loadArtifacts])
  const opener = useRef<OpenArtifact>(() => undefined)
  useEffect(() => {
    opener.current = (content, language) =>
      void attempt(async () => {
        const title = (language === 'markdown' ? content.trim().split('\n', 1)[0]!.replace(/^[#>*\s-]+/, '') : /<title>([^<]+)<\/title>/i.exec(content)?.[1]) || t('artifact.untitled', { language })
        const a = await api.addArtifact({ chatId: chatId!, title: title.slice(0, 200), language, content })
        setArtifactId(a.id)
        await loadArtifacts(chatId!)
      })
  })
  const open = useCallback<OpenArtifact>((content, language) => opener.current(content, language), [])

  const go = (path: string) => (e: React.MouseEvent) => {
    if (e.ctrlKey || e.metaKey || e.shiftKey) return
    e.preventDefault()
    navigate(path)
    setMenu(false)
  }

  const warning = problem ?? failure ?? (models?.length === 0 ? 'no_models' : null)
  const pages = guest ? [] : [
    ['/jobs', 'nav.jobs'],
    ...(local ? [['/code', 'nav.code']] as const : []),
    ['/projects', 'nav.projects'],
    ['/assistants', 'nav.assistants'],
    ['/knowledge', 'nav.knowledge'],
    ['/study', 'nav.study'],
    ['/pictures', 'nav.pictures'],
  ] as const
  // Seyrek açılan sayfalar kapalı durur ki sohbet listesine yer kalsın.
  const settings = [
    ...(guest ? [] : [['/memory', 'nav.memory']] as const),
    ...(role === 'owner' ? [['/models', 'nav.models'], ['/compare', 'nav.compare'], ['/speech', 'nav.speech'], ['/update', 'nav.update']] as const : []),
    ...(guest ? [] : [['/tools', 'nav.tools']] as const),
    ...(local ? [['/users', 'nav.users'], ['/apps', 'nav.apps'], ['/connections', 'nav.connections'], ['/web-search', 'nav.search'], ['/devices', 'nav.devices'], ['/backups', 'nav.backups']] as const : []),
    ['/trash', 'nav.trash'],
  ] as const
  const inSettings = settings.some(([href]) => href === path)
  const page = ([href, label]: (typeof pages | typeof settings)[number]) => (
    <a key={href} className="page" href={href} aria-current={path === href ? 'page' : undefined} onClick={go(href)}>{t(label)}</a>
  )
  // Seçim yapılmadıysa sohbetin son sorusu nasılsa öyle sürer.
  const [toolChoice, setToolChoice] = useState<{ chat: string | null; on: boolean } | null>(null)
  const tools = toolChoice?.chat === chatId ? toolChoice.on : (messages?.findLast((m) => m.role === 'user')?.tools ?? Boolean(workspaceId))
  const toolScore = toolScores.find((s) => s.model === model)
  const toolWarning = guest || !models?.find((m) => m.name === model)?.tools ? null
    : !toolScore ? t('tools.unmeasured') : toolScore.passed / toolScore.total < 0.8 ? t('tools.weak', { passed: toolScore.passed, total: toolScore.total }) : ''
  const canSend = problem === null && model !== ''

  return (
    <div className={artifactId ? 'app with-panel' : 'app'}>
      <button type="button" className="menu" aria-expanded={menu} onClick={() => setMenu(!menu)}>
        {t(menu ? 'nav.close' : 'nav.open')}
      </button>
      <nav className={menu ? 'side open' : 'side'} aria-label={t('nav.chats')}>
        <a className="new" href="/" onClick={go('/')}>{t('nav.new')}</a>
        <ChatList chats={chats} folders={folders} chatId={chatId} go={go} attempt={attempt} onChanged={refresh} />
        <div className="pages">
          {pages.map(page)}
          <details key={String(inSettings)} open={inSettings}>
            <summary className="page">{t('nav.settings')}</summary>
            {settings.map(page)}
            <label className="language">{t('nav.language')} <select value={language} onChange={(e) => setLanguage(e.target.value)}>{Object.entries(languages).map(([k, name]) => <option key={k} value={k}>{name}</option>)}</select></label>
          </details>
        </div>
        <p className={problem ? 'engine down' : 'engine'}>
          {problem === 'network' ? t('service.down') : problem ? t('engine.down') : health ? t('engine.ok', { version: health.engine.version }) : t('engine.checking')}
        </p>
      </nav>
      {onModels ? (
        <ModelsPage models={installed} model={model} onModel={choose} onChanged={refreshModels} problem={problem} />
      ) : path === '/compare' ? (
        <ComparePage models={models} problem={problem} />
      ) : path === '/jobs' ? (
        <JobsPage local={local} models={models} model={model} onModel={choose} version={version} onStarted={refresh} />
      ) : path === '/update' && role === 'owner' ? (
        <UpdatesPage />
      ) : path === '/users' && local ? (
        <UsersPage models={models} />
      ) : path === '/apps' && local ? (
        <AppsPage models={installed} />
      ) : path === '/code' ? (
        <CodePage local={local} models={models} model={model} onModel={choose} onStarted={refresh} />
      ) : path === '/pictures' ? (
        <PicturesPage />
      ) : path === '/speech' ? (
        <SpeechPage />
      ) : path === '/tools' ? (
        <ToolsPage local={local} />
      ) : path === '/connections' && local ? (
        <ConnectionsPage />
      ) : path === '/web-search' ? (
        <WebSearchPage />
      ) : path === '/devices' ? (
        <DevicesPage />
      ) : path === '/backups' ? (
        <BackupsPage />
      ) : path === '/assistants' ? (
        <AssistantsPage models={models} />
      ) : onProject ? (
        <ProjectPage key={onProject.id} project={onProject} chats={chats} local={local} models={models} installed={installed} onChanged={refresh} onStart={() => { setProjectId(onProject.id); navigate('/') }} />
      ) : path.startsWith('/projects') ? (
        <ProjectsPage projects={projects ?? []} local={local} models={models} onChanged={refresh} />
      ) : path === '/memory' ? (
        <MemoryPage memories={memories} onMemories={setMemories} />
      ) : path === '/knowledge' ? (
        <KnowledgePage local={local} models={installed} />
      ) : (path === '/study' || noteId) && !guest ? (
        <StudyPage key={noteId} fileId={noteId} models={models} model={model} onModel={choose} />
      ) : studyId && !guest ? (
        <StudySetPage key={studyId} id={studyId} canSpeak={canSpeak} />
      ) : fileId ? (
        <FilePage id={fileId} canStudy={!guest} />
      ) : path === '/trash' ? (
        <TrashPage onChanged={refresh} />
      ) : (
      <main className={chatId ? 'chat' : 'home'}>
        {chatId === null ? (
          <header className="welcome">
            <h1>{t('home.title')}</h1>
            <p>{t('home.body')}</p>
          </header>
        ) : messages ? (
          <Conversation
            onOpen={open}
            onSpeak={canSpeak ? (id) => void attempt(() => speakAnswer(chatId, id)) : undefined}
            header={chat && (
              <>
                <ChatSettings key={chat.id} canShare={!guest} chat={chat} folders={folders} collections={collections} projects={projects ?? []} attempt={attempt} onChanged={refresh} onTrashed={() => { navigate('/'); void refresh() }} />
                {artifacts.length > 0 && <p className="artifacts">{t('artifact.list')} {artifacts.map((a) => <button key={a.id} type="button" className="quiet" onClick={() => setArtifactId(a.id)}>{a.title}</button>)}</p>}
              </>
            )}
            onEdit={canSend && !runId ? (id, text) => send(text, { editOf: id }) : undefined}
            onBranch={runId ? undefined : (id) => void attempt(async () => { await api.selectBranch(chatId, id); await reload() })}
            key={chatId}
            messages={messages}
            footer={workspaceId ? (local && <WorkspaceCard key={workspaceId} id={workspaceId} version={messages} />) : job && <JobCard key={job.id} job={job} onChanged={() => void reload()} onReport={setArtifactId} />}
            onRegenerate={canSend && !runId ? (id) => void attempt(async () => { await api.regenerate(chatId, id, model); await reload() }) : undefined}
          />
        ) : (
          <p className="state">{error === 'not_found' ? t('chat.missing') : error ? errorText(error) : t('chat.loading')}</p>
        )}
        {messages && !runId && !job && !chat?.memoryOff && <Suggestion memories={memories} onMemories={setMemories} attempt={attempt} />}
        {warning && <p className="warning" role="alert">{errorText(warning)}</p>}
        {talk && <TalkBar state={talk} onStop={stopTalk} />}
        {!talk && (chatId === null || messages) && (
          <Composer
            prompts={prompts}
            skills={skills}
            assistants={chatId === null ? assistants : []}
            assistant={assistantId}
            onAssistant={setAssistantId}
            collections={chatId === null ? collections : []}
            collection={collectionId}
            onCollection={setCollectionId}
            memoryOff={chatId === null && !guest ? memoryOff : null}
            onMemoryOff={setMemoryOff}
            projects={chatId === null ? (projects ?? []) : []}
            project={projectId}
            onProject={setProjectId}
            key={chatId ?? 'new'}
            models={models}
            model={model}
            onModel={choose}
            canSend={canSend}
            limited={guest}
            canSearch={canSearch}
            toolWarning={toolWarning}
            tools={tools}
            onTools={(on) => setToolChoice({ chat: chatId, on })}
            canDictate={canDictate}
            onDictate={async (wav) => { let text = ''; await attempt(async () => { text = await api.transcribe(await wav) }); return text }}
            attempt={attempt}
            onTalk={canDictate && canSpeak && canSend && !runId ? () => void attempt(startTalk) : undefined}
            running={runId !== undefined}
            onSend={(text, images, files, web, skill) => send(text, { ...(skill && { skill }), ...(images.length && { images }), ...(files.length && { files }), ...(web && { web }), ...(tools && toolWarning !== null && { tools }) })}
            onAttach={async (file) => {
              let added: Added | null = null
              await attempt(async () => {
                if (file.type.startsWith('image/')) {
                  const data = await shrink(file).catch(() => { throw new ApiError('bad_image') })
                  added = { image: await api.addImage(data) }
                } else if (/^(audio|video)\//.test(file.type)) {
                  const wav = await toWav(file).catch(() => { throw new ApiError('bad_audio') })
                  const text = await api.transcribe(wav)
                  if (!text) throw new ApiError('no_speech')
                  added = { file: await api.addFile(`${file.name}.txt`, await toBase64(new Blob([text]))) }
                } else {
                  if (file.size > MAX_FILE_BYTES) throw new ApiError('file_too_big')
                  added = { file: await api.addFile(file.name, await toBase64(file)) }
                }
              })
              return added
            }}
            onStop={() => runId && void attempt(() => api.cancel(runId))}
          />
        )}
      </main>
      )}
      {artifactId && <ArtifactPanel reading={artifactId === job?.artifactId} key={artifactId} id={artifactId} model={model} onClose={() => setArtifactId(null)} onDeleted={() => { setArtifactId(null); void loadArtifacts(chatId!).catch(() => undefined) }} />}
    </div>
  )
}
