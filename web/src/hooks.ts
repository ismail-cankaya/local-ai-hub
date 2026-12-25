import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore, type MouseEvent } from 'react'
import { runJob } from './python'
import { api, UNPAIRED, ApiError, codeOf, followRun, type Assistant, type Project, type Prompt, type Skill, type Chat, type Collection, type Download, type Folder, type Health, type Memories, type Job, type Message, type Model, type Resources, type Score, type Session } from './api'

const NAVIGATED = 'hub:navigate'

/** Bağlantıyı sayfayı yeniden yüklemeden açar; yeni sekme kısayolları çalışmayı sürdürür. */
export function follow(e: MouseEvent<HTMLAnchorElement>) {
  if (e.ctrlKey || e.metaKey || e.shiftKey) return
  e.preventDefault()
  navigate(e.currentTarget.pathname + e.currentTarget.hash)
}

export function navigate(path: string) {
  history.pushState(null, '', path)
  dispatchEvent(new Event(NAVIGATED))
}

export function usePath(): string {
  return useSyncExternalStore(
    (notify) => {
      addEventListener('popstate', notify)
      addEventListener(NAVIGATED, notify)
      return () => {
        removeEventListener('popstate', notify)
        removeEventListener(NAVIGATED, notify)
      }
    },
    () => location.pathname,
  )
}

/** Servis ve motor durumunu izler; kapalıyken daha sık bakar. */
export function useHealth() {
  const [health, setHealth] = useState<Health | null>(null)
  const [problem, setProblem] = useState<string | null>(null)
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>
    let stopped = false
    const check = async () => {
      let code: string | null
      try {
        const h = await api.health()
        if (stopped) return
        setHealth(h)
        code = h.engine.ok ? null : (h.engine.errorCode ?? 'engine_error')
      } catch {
        code = 'network'
      }
      if (stopped) return
      setProblem(code)
      timer = setTimeout(check, code ? 3000 : 15000)
    }
    void check()
    return () => {
      stopped = true
      clearTimeout(timer)
    }
  }, [])
  return { health, problem }
}

const MODEL_KEY = 'hub.model'

export function useModels(ready: boolean) {
  const [models, setModels] = useState<Model[] | null>(null)
  const [chosen, setChosen] = useState(() => localStorage.getItem(MODEL_KEY) ?? '')
  const refresh = useCallback(() => api.models().then(setModels, () => undefined), [])
  useEffect(() => {
    if (ready) void refresh()
  }, [ready, refresh])
  const chat = useMemo(() => models?.filter((m) => !m.embedding) ?? null, [models])
  const model = chat?.some((m) => m.name === chosen) ? chosen : (chat?.[0]?.name ?? '')
  const choose = useCallback((name: string) => {
    localStorage.setItem(MODEL_KEY, name)
    setChosen(name)
  }, [])
  return { models: chat, installed: models, model, choose, refresh }
}

/** Kişinin yetkisi olmayan alan boş görünür. */
const allowed = <T,>(ask: Promise<T>, none: T) => ask.catch((e: unknown) => { if (e instanceof ApiError && e.code === 'not_allowed') return none; throw e })

export function useChats() {
  const [chats, setChats] = useState<Chat[]>([])
  const [folders, setFolders] = useState<Folder[]>([])
  const [projects, setProjects] = useState<Project[] | null>(null)
  const [memories, setMemories] = useState<Memories>({ memories: [], suggest: true })
  const refresh = useCallback(async () => {
    await Promise.all([api.chats().then(setChats), api.folders().then(setFolders), allowed(api.projects(), []).then(setProjects), allowed(api.memories(), { memories: [], suggest: false }).then(setMemories)]).catch(() => undefined)
  }, [])
  return { chats, folders, projects, memories, setMemories, refresh }
}

/** Asistanlar, hazır istemler ve bilgi havuzları; sayfa değişince yeniden okunur. */
export function useLibrary(path: string, connected: boolean) {
  const [library, setLibrary] = useState<{ assistants: Assistant[]; prompts: Prompt[]; skills: Skill[]; collections: Collection[]; toolScores: Score[]; canSearch: boolean; canDictate: boolean; canSpeak: boolean }>({ assistants: [], prompts: [], skills: [], collections: [], toolScores: [], canSearch: false, canDictate: false, canSpeak: false })
  useEffect(() => {
    if (!connected) return
    Promise.all([allowed(api.assistants(), []), allowed(api.prompts(), []), allowed(api.collections(), []), allowed(api.webSearch().then((x) => x.ready), false), api.speech(), api.voice(), allowed(api.tools().then((x) => x.scores), []), allowed(api.skills(), [])]).then(([assistants, prompts, collections, canSearch, speech, voice, toolScores, skills]) => setLibrary({ assistants, prompts, skills, collections, toolScores, canSearch, canDictate: speech.ready, canSpeak: voice.ready }), () => undefined)
  }, [path, connected])
  return library
}

/** Bir sohbetin mesajları ve süren cevabı. */
export function useConversation(id: string | null, connected: boolean) {
  const [state, setState] = useState<{ id: string | null; messages: Message[] | null; job?: Job | null; workspaceId?: string; error: string | null }>({ id, messages: null, error: null })
  const current = useRef(id)
  current.current = id

  const reload = useCallback(async () => {
    if (!id) return
    try {
      const { messages, job, workspaceId } = await api.chat(id)
      if (current.current === id) setState({ id, messages, job, workspaceId, error: null })
    } catch (e) {
      // Bağlantı kesildiyse eldeki sohbet ekranda kalır, bağlantı gelince yenilenir.
      if (current.current === id && !(e instanceof ApiError && e.code === 'network')) setState({ id, messages: null, error: codeOf(e) })
    }
  }, [id])

  useEffect(() => {
    if (connected) void reload()
  }, [reload, connected])

  const messages = state.id === id ? state.messages : null
  const last = messages?.at(-1)
  const runId = last?.status === 'running' ? last.runId : undefined

  useEffect(() => {
    if (!runId) return
    const patch = (p: Partial<Message>) =>
      setState((s) => ({ ...s, messages: s.messages?.map((m) => (m.runId === runId ? { ...m, ...p } : m)) ?? null }))
    // Parçalar ekran yenilenme hızında çizilir.
    let frame = 0
    let text = ''
    let retry: ReturnType<typeof setTimeout>
    const flush = () => {
      frame = 0
      patch({ content: text })
    }
    const stop = followRun(runId, {
      onText: (next) => {
        text = next
        frame ||= requestAnimationFrame(flush)
      },
      onState: (state) => patch(state),
      onDone: (status, errorCode) => {
        cancelAnimationFrame(frame)
        patch(text ? { content: text, status, errorCode } : { status, errorCode })
      },
      onLost: () => {
        retry = setTimeout(reload, 2000)
      },
    })
    return () => {
      cancelAnimationFrame(frame)
      clearTimeout(retry)
      stop()
    }
  }, [runId, reload])

  return { messages, workspaceId: state.id === id ? state.workspaceId : undefined, job: state.id === id ? state.job : null, error: state.id === id ? state.error : null, runId, reload }
}

/** İndirmeleri izler; süren indirme varken saniyede bir bakar. */
export function useDownloads(onComplete: () => void) {
  const [downloads, setDownloads] = useState<Download[]>([])
  const active = downloads.some((d) => d.status === 'running')
  const wasActive = useRef(false)
  useEffect(() => {
    if (wasActive.current && !active) onComplete()
    wasActive.current = active
  }, [active, onComplete])
  useEffect(() => {
    const load = () => void api.downloads().then(setDownloads, () => undefined)
    load()
    if (!active) return
    const timer = setInterval(load, 1000)
    return () => clearInterval(timer)
  }, [active])
  return { downloads, setDownloads, active }
}

/** Donanım durumunu sayfa açıkken 5 saniyede bir okur. */
export function useResources() {
  const [resources, setResources] = useState<Resources | null>(null)
  const refresh = useCallback(() => api.resources().then(setResources, () => undefined), [])
  useEffect(() => {
    void refresh()
    const timer = setInterval(refresh, 5000)
    return () => clearInterval(timer)
  }, [refresh])
  return { resources, refresh }
}

/** Bu tarayıcının kim olduğunu sorar; servis kapalıysa açılana kadar yineler. */
export function useSession() {
  const [session, setSession] = useState<Session | null>(null)
  const [attempt, setAttempt] = useState(0)
  const recheck = useCallback(() => setAttempt((n) => n + 1), [])
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout>
    api.session().then(setSession, () => {
      timer = setTimeout(recheck, 3000)
    })
    return () => clearTimeout(timer)
  }, [attempt, recheck])
  useEffect(() => {
    addEventListener(UNPAIRED, recheck)
    return () => removeEventListener(UNPAIRED, recheck)
  }, [recheck])
  return { session, recheck }
}

/**
 * Başka cihazdaki değişiklikleri izler. Tarayıcı bir adrese en çok 6 bağlantı açtığı için
 * yalnızca görünen sekme bağlı kalır; sekme dönünce her şey bir kez yenilenir (id = null).
 */
export function useLiveSync(enabled: boolean, onChange: (chatId: string | null) => void) {
  const handler = useRef(onChange)
  useEffect(() => {
    handler.current = onChange
  })
  useEffect(() => {
    if (!enabled) return
    let es: EventSource | null = null
    let lost = false
    const open = () => {
      es = new EventSource('/api/v1/events')
      es.addEventListener('change', (e) => handler.current((JSON.parse((e as MessageEvent<string>).data) as { id: string }).id))
      es.addEventListener('python', (e) => void runJob((JSON.parse((e as MessageEvent<string>).data) as { id: string }).id))
      es.addEventListener('error', () => {
        lost = true
      })
      // Servis yeniden başladıysa arada olanlar bu açılışla okunur.
      es.addEventListener('open', () => {
        if (lost) handler.current(null)
        lost = false
      })
    }
    const onVisibility = () => {
      es?.close()
      if (document.hidden) return
      open()
      handler.current(null)
    }
    if (!document.hidden) open()
    document.addEventListener('visibilitychange', onVisibility)
    return () => {
      document.removeEventListener('visibilitychange', onVisibility)
      es?.close()
    }
  }, [enabled])
}
