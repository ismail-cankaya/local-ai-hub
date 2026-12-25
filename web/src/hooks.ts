import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react'
import { api, ApiError, codeOf, followRun, type Chat, type Health, type Message, type Model } from './api'

const NAVIGATED = 'hub:navigate'

export function navigate(path: string) {
  history.pushState(null, '', path)
  dispatchEvent(new Event(NAVIGATED))
}

export function useChatId(): string | null {
  const path = useSyncExternalStore(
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
  return /^\/chats\/([^/]+)$/.exec(path)?.[1] ?? null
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
  useEffect(() => {
    if (!ready) return
    let stopped = false
    api.models().then((m) => !stopped && setModels(m), () => undefined)
    return () => {
      stopped = true
    }
  }, [ready])
  const model = models?.some((m) => m.name === chosen) ? chosen : (models?.[0]?.name ?? '')
  const choose = useCallback((name: string) => {
    localStorage.setItem(MODEL_KEY, name)
    setChosen(name)
  }, [])
  return { models, model, choose }
}

export function useChats() {
  const [chats, setChats] = useState<Chat[]>([])
  const refresh = useCallback(() => api.chats().then(setChats, () => undefined), [])
  return { chats, refresh }
}

/** Bir sohbetin mesajları ve süren cevabı. */
export function useConversation(id: string | null, connected: boolean) {
  const [state, setState] = useState<{ id: string | null; messages: Message[] | null; error: string | null }>({ id, messages: null, error: null })
  const current = useRef(id)
  current.current = id

  const reload = useCallback(async () => {
    if (!id) return
    try {
      const { messages } = await api.chat(id)
      if (current.current === id) setState({ id, messages, error: null })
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

  return { messages, error: state.id === id ? state.error : null, runId, reload }
}
