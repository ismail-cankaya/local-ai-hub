import { useSyncExternalStore } from 'react'
import { api } from './api'
import { openPlayer, type Player } from './audio'

/** Okunan cevap; aynı anda tek cevap okunur. */
let current: { id: string; stop: AbortController; player: Player } | null = null
const listeners = new Set<() => void>()
const set = (next: typeof current) => {
  current = next
  listeners.forEach((l) => l())
}

export function useSpeaking(): string | null {
  return useSyncExternalStore((l) => { listeners.add(l); return () => listeners.delete(l) }, () => current?.id ?? null)
}

export function stopSpeaking() {
  current?.stop.abort()
  set(null)
}

/** Sesleri sırayla çalar; biri çalarken sonraki hazırlanır. load ses kalmayınca null döner. */
export async function playAll(id: string, load: (n: number, signal: AbortSignal) => Promise<ArrayBuffer | null>, onStart?: () => void) {
  stopSpeaking()
  const stop = new AbortController()
  // Tıklamayla açılmalı: tarayıcı kendiliğinden başlayan sesi engeller.
  const player = openPlayer()
  const mine = { id, stop, player }
  set(mine)
  try {
    let next = load(0, stop.signal)
    for (let n = 1; ; n++) {
      const sound = await next
      if (!sound || stop.signal.aborted) return
      next = load(n, stop.signal)
      next.catch(() => undefined) // sırası gelince bildirilir
      if (n === 1) onStart?.()
      await player.play(sound, stop.signal)
    }
  } catch (e) {
    if (!stop.signal.aborted) throw e
  } finally {
    stop.abort()
    player.close()
    if (current === mine) set(null)
  }
}

export const speakAnswer = (chatId: string, messageId: string, onStart?: () => void) => playAll(messageId, (n, signal) => api.sentence(chatId, messageId, n, signal), onStart)

export const pauseSpeaking = () => current?.player.pause()
export const resumeSpeaking = () => current?.player.resume()
