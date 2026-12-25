import { codeOf } from './api'

export type TalkState = 'listening' | 'hearing' | 'transcribing' | 'thinking' | 'speaking'

/** Sorulan sorunun okunan cevabı. */
export interface Reading {
  done: Promise<void>
  pause: () => void
  resume: () => void
  /** Okumayı ve süren üretimi keser; yeni soru sorulabilir olunca tamamlanır. */
  stop: () => Promise<void>
}

export interface Microphone {
  guard: (speaking: boolean) => void
  close: () => void
}

interface Parts {
  listen: (onStart: () => void, onEnd: (wav: Blob) => void) => Promise<Microphone>
  transcribe: (wav: Blob) => Promise<string>
  ask: (text: string, onSpeaking: () => void) => Promise<Reading>
  onState: (state: TalkState) => void
  onError: (code: string) => void
}

/**
 * Sesli sohbet: dinler, yazıya döker, sorar, cevabı okur, yeniden dinler.
 * Söze girilince okuma önce durur; gerçekten bir şey söylendiyse cevap kesilir, yalnızca gürültüyse okuma sürer.
 */
export class Talk {
  private microphone: Microphone | null = null
  private reading: Reading | null = null
  private draft = ''
  private hearing = false
  private transcribing = 0
  private asking = false
  private spoken = false
  private closed = false

  constructor(private parts: Parts) {}

  async start() {
    const microphone = await this.parts.listen(this.heard, (wav) => void this.said(wav))
    if (this.closed) return microphone.close()
    this.microphone = microphone
    this.show()
  }

  async stop() {
    this.closed = true
    this.microphone?.close()
    await this.reading?.stop()
  }

  private show() {
    if (this.closed) return
    const state = this.hearing ? 'hearing' : this.transcribing ? 'transcribing' : this.asking ? 'thinking' : this.reading ? (this.spoken ? 'speaking' : 'thinking') : 'listening'
    this.microphone?.guard(state === 'speaking')
    this.parts.onState(state)
  }

  private heard = () => {
    this.hearing = true
    this.reading?.pause()
    this.show()
  }

  private async said(wav: Blob) {
    this.hearing = false
    this.transcribing++
    this.show()
    try {
      const text = (await this.parts.transcribe(wav)).trim()
      if (text) this.draft = this.draft ? `${this.draft} ${text}` : text
    } catch (e) {
      this.parts.onError(codeOf(e))
    }
    this.transcribing--
    await this.advance()
  }

  /** Konuşma bittiyse birikeni sorar. Düşünürken verilen arayla bölünen söz böylece tek soru olur. */
  private async advance() {
    if (this.closed || this.asking) return
    if (this.hearing || this.transcribing) return this.show()
    const text = this.draft
    if (!text) {
      this.reading?.resume()
      return this.show()
    }
    this.draft = ''
    this.asking = true
    this.spoken = false
    this.show()
    const old = this.reading
    this.reading = null
    try {
      await old?.stop()
      const reading = await this.parts.ask(text, () => {
        this.spoken = true
        this.show()
      })
      if (this.closed) return void reading.stop()
      this.reading = reading
      if (this.hearing || this.transcribing) reading.pause()
      const finished = () => {
        if (this.reading !== reading) return
        this.reading = null
        this.show()
      }
      reading.done.then(finished, (e) => {
        this.parts.onError(codeOf(e))
        finished()
      })
    } catch (e) {
      this.parts.onError(codeOf(e))
    } finally {
      this.asking = false
      this.show()
    }
    if (this.draft) await this.advance()
  }
}
