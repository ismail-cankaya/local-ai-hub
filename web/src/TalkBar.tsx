import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, codeOf } from './api'
import { listen } from './audio'
import { t } from './i18n'
import { pauseSpeaking, resumeSpeaking, speakAnswer, stopSpeaking } from './speaker'
import { Talk, type TalkState } from './talk'

interface Options {
  chatId: string | null
  ask: (chatId: string | null, text: string) => Promise<{ id: string; runId: string }>
  onAsked: (chatId: string) => Promise<void>
  onError: (code: string | null) => void
}

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms))

/** Önceki cevap kesilirken servis kısa süre meşgul görünür. */
async function whenFree<T>(action: () => Promise<T>): Promise<T> {
  for (let i = 0; ; i++) {
    try {
      return await action()
    } catch (e) {
      if (codeOf(e) !== 'chat_busy' || i === 20) throw e
      await wait(250)
    }
  }
}

/** Sesli sohbeti açık sohbete bağlar; başka bir sayfaya geçilince konuşma biter. */
export function useTalk(options: Options) {
  const [state, setState] = useState<TalkState | null>(null)
  const latest = useRef(options)
  latest.current = options
  const active = useRef<{ talk: Talk; chatId: string | null } | null>(null)

  const stopTalk = useCallback(() => {
    void active.current?.talk.stop()
    active.current = null
    setState(null)
  }, [])

  const { chatId } = options
  useEffect(() => {
    if (active.current && active.current.chatId !== chatId) stopTalk()
    // Başka sohbete geçince okunan cevap susar; konuşma sürüyorsa okumayı o yönetir.
    return () => { if (!active.current) stopSpeaking() }
  }, [chatId, stopTalk])
  useEffect(() => stopTalk, [stopTalk])

  const startTalk = async () => {
    stopSpeaking()
    const mine: { talk: Talk; chatId: string | null } = {
      chatId,
      talk: new Talk({
        listen,
        transcribe: api.transcribe,
        ask: async (text, onSpeaking) => {
          latest.current.onError(null)
          const { id, runId } = await whenFree(() => latest.current.ask(mine.chatId, text))
          mine.chatId = id
          const answer = (await api.chat(id)).messages.at(-1)!
          await latest.current.onAsked(id)
          return {
            done: speakAnswer(id, answer.id, onSpeaking),
            pause: pauseSpeaking,
            resume: resumeSpeaking,
            stop: async () => {
              stopSpeaking()
              await api.cancel(runId).catch(() => undefined) // bitmiş olabilir
            },
          }
        },
        onState: (s) => { if (active.current === mine) setState(s) },
        onError: (code) => { if (active.current === mine) latest.current.onError(code) },
      }),
    }
    active.current = mine
    try {
      await mine.talk.start()
    } catch {
      stopTalk()
      throw new ApiError('no_microphone')
    }
  }
  return { talk: state, startTalk, stopTalk }
}

export function TalkBar({ state, onStop }: { state: TalkState; onStop: () => void }) {
  return (
    <div className={`talk ${state}`}>
      <span className="pulse" aria-hidden="true" />
      <p role="status">{t(`talk.${state}`)}</p>
      <button type="button" className="stop" onClick={onStop}>{t('talk.stop')}</button>
    </div>
  )
}
