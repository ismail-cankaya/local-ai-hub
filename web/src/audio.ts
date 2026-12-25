import { Endpointer, FRAME, RATE } from './endpointer'
import type { Microphone } from './talk'

/** Kanalları tek kanala indirip 16 bit WAV yazar. */
export function encodeWav(channels: Float32Array[]): Blob {
  const length = channels[0]?.length ?? 0
  const view = new DataView(new ArrayBuffer(44 + length * 2))
  const text = (at: number, s: string) => [...s].forEach((c, i) => view.setUint8(at + i, c.charCodeAt(0)))
  text(0, 'RIFF')
  view.setUint32(4, 36 + length * 2, true)
  text(8, 'WAVEfmt ')
  view.setUint32(16, 16, true)
  view.setUint16(20, 1, true)
  view.setUint16(22, 1, true)
  view.setUint32(24, RATE, true)
  view.setUint32(28, RATE * 2, true)
  view.setUint16(32, 2, true)
  view.setUint16(34, 16, true)
  text(36, 'data')
  view.setUint32(40, length * 2, true)
  for (let i = 0; i < length; i++) {
    let sum = 0
    for (const c of channels) sum += c[i]!
    view.setInt16(44 + i * 2, Math.max(-1, Math.min(1, sum / channels.length)) * 0x7fff, true)
  }
  return new Blob([view.buffer as ArrayBuffer], { type: 'audio/wav' })
}

/** Tarayıcının açabildiği her sesi servisin okuduğu biçime çevirir. */
export async function toWav(file: Blob): Promise<Blob> {
  const audio = await new OfflineAudioContext(1, 1, RATE).decodeAudioData(await file.arrayBuffer())
  return encodeWav(Array.from({ length: audio.numberOfChannels }, (_, i) => audio.getChannelData(i)))
}

export interface Recording {
  stop: () => Promise<Blob>
  cancel: () => void
}

export async function record(): Promise<Recording> {
  const stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true } })
  const recorder = new MediaRecorder(stream)
  const parts: Blob[] = []
  recorder.ondataavailable = (e) => parts.push(e.data)
  const release = () => stream.getTracks().forEach((track) => track.stop())
  recorder.start()
  return {
    stop: () =>
      new Promise((resolve, reject) => {
        recorder.onstop = () => {
          release()
          toWav(new Blob(parts, { type: recorder.mimeType })).then(resolve, reject)
        }
        recorder.stop()
      }),
    cancel: () => {
      recorder.stop()
      release()
    },
  }
}

/** Mikrofonu sürekli dinler; her konuşmayı başlayınca ve WAV olarak bitince bildirir. */
export async function listen(onStart: () => void, onEnd: (wav: Blob) => void): Promise<Microphone> {
  const stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true, autoGainControl: true } })
  const context = new AudioContext()
  const close = () => {
    stream.getTracks().forEach((track) => track.stop())
    void context.close()
  }
  try {
    await context.resume()
    await context.audioWorklet.addModule('/capture.js')
  } catch (e) {
    close()
    throw e
  }
  const endpointer = new Endpointer(onStart, (parts) => onEnd(encodeWav([join(parts)])))
  const node = new AudioWorkletNode(context, 'capture', { numberOfOutputs: 0 })
  const resample = resampler(context.sampleRate, (frame) => endpointer.push(frame))
  node.port.onmessage = (e: MessageEvent<Float32Array>) => resample(e.data)
  context.createMediaStreamSource(stream).connect(node)
  return { guard: (speaking) => { endpointer.guarded = speaking }, close }
}

function join(parts: Float32Array[]) {
  const all = new Float32Array(parts.length * FRAME)
  parts.forEach((p, i) => all.set(p, i * FRAME))
  return all
}

/** 16 kHz'e indirir ve 20 ms'lik parçalara böler. */
export function resampler(rate: number, onFrame: (frame: Float32Array) => void) {
  let frame = new Float32Array(FRAME)
  let filled = 0
  let phase = 0
  let sum = 0
  let count = 0
  return (samples: Float32Array) => {
    for (const s of samples) {
      sum += s
      count++
      phase += RATE
      if (phase < rate) continue
      phase -= rate
      frame[filled++] = sum / count
      sum = 0
      count = 0
      if (filled < FRAME) continue
      onFrame(frame)
      frame = new Float32Array(FRAME)
      filled = 0
    }
  }
}

export interface Player {
  pause: () => void
  resume: () => void
  /** Ses bitince ya da kesilince tamamlanır. */
  play: (sound: ArrayBuffer, signal: AbortSignal) => Promise<void>
  close: () => void
}

export function openPlayer(): Player {
  const context = new AudioContext()
  void context.resume()
  return {
    play: async (sound, signal) => {
      const buffer = await context.decodeAudioData(sound)
      if (signal.aborted) return
      const source = context.createBufferSource()
      source.buffer = buffer
      source.connect(context.destination)
      await new Promise<void>((done) => {
        source.onended = () => done()
        signal.addEventListener('abort', () => { source.stop(); done() }, { once: true })
        source.start()
      })
    },
    pause: () => void context.suspend(),
    resume: () => void context.resume(),
    close: () => void context.close(),
  }
}
