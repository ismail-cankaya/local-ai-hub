import { expect, test, vi } from 'vitest'
import { Endpointer, FRAME } from './endpointer'
import { Talk, type Reading } from './talk'

const settle = () => new Promise((r) => setTimeout(r, 5))

async function setup() {
  const states: string[] = []
  const asked: string[] = []
  const readings: (Reading & { log: string[]; finish: () => void; speak: () => void })[] = []
  let start = () => {}
  let end: (wav: Blob) => void = () => {}
  let answer = (_: string) => {}
  const microphone = { guard: vi.fn(), close: vi.fn() }
  const talk = new Talk({
    listen: async (s, e) => { start = s; end = e; return microphone },
    transcribe: () => new Promise((r) => { answer = r }),
    ask: async (text, onSpeaking) => {
      asked.push(text)
      const log: string[] = []
      let finish = () => {}
      const done = new Promise<void>((r) => { finish = r })
      const reading = { log, finish, speak: onSpeaking, done, pause: () => log.push('pause'), resume: () => log.push('resume'), stop: async () => void log.push('stop') }
      readings.push(reading)
      return reading
    },
    onState: (s) => states.push(s),
    onError: (c) => states.push(`hata:${c}`),
  })
  await talk.start()
  const say = async (text: string) => { start(); end(new Blob()); answer(text); await settle() }
  return { talk, states, asked, readings, microphone, say, start: () => start(), end: () => end(new Blob()), answer: (t: string) => answer(t) }
}

test('konuşma el değmeden döner', async () => {
  const x = await setup()
  await x.say('hava nasıl')
  x.readings[0]!.speak()
  x.readings[0]!.finish()
  await settle()
  await x.say('ya yarın')
  expect(x.asked).toEqual(['hava nasıl', 'ya yarın'])
  expect(x.states.filter((s, i) => s !== x.states[i - 1])).toEqual(['listening', 'hearing', 'transcribing', 'thinking', 'speaking', 'listening', 'hearing', 'transcribing', 'thinking'])
})

test('araya girince susar ve yeni soruyu sorar', async () => {
  const x = await setup()
  await x.say('uzun anlat')
  x.readings[0]!.speak()
  expect(x.microphone.guard).toHaveBeenLastCalledWith(true)
  await x.say('dur, kısa anlat')
  expect(x.readings[0]!.log).toEqual(['pause', 'stop'])
  expect(x.asked).toEqual(['uzun anlat', 'dur, kısa anlat'])
})

test('öksürük cevabı kesmez, okuma sürer', async () => {
  const x = await setup()
  await x.say('anlat')
  x.readings[0]!.speak()
  await x.say('')
  expect(x.readings[0]!.log).toEqual(['pause', 'resume'])
  expect(x.asked).toEqual(['anlat'])
  expect(x.states.at(-1)).toBe('speaking')
})

test('düşünme arasıyla bölünen söz tek soru olur', async () => {
  const x = await setup()
  x.start()
  x.end()
  const first = x.answer
  x.start() // yazıya dökülürken konuşma sürdü
  first('yarın sabah')
  await settle()
  expect(x.asked).toEqual([])
  x.end()
  x.answer('saat dokuzda uyandır')
  await settle()
  expect(x.asked).toEqual(['yarın sabah saat dokuzda uyandır'])
})

test('kapatınca mikrofon ve okuma biter', async () => {
  const x = await setup()
  await x.say('anlat')
  await x.talk.stop()
  expect(x.microphone.close).toHaveBeenCalled()
  expect(x.readings[0]!.log).toEqual(['stop'])
})

const tone = (level: number) => Float32Array.from({ length: FRAME }, (_, i) => level * Math.SQRT2 * Math.sin(i / 3))
function listen(plan: [level: number, frames: number][], guarded = false) {
  const events: string[] = []
  let at = 0
  const e = new Endpointer(() => events.push(`başladı ${at}`), (s) => events.push(`bitti ${s.length}`))
  e.guarded = guarded
  for (const [level, frames] of plan) for (let i = 0; i < frames; i++, at++) e.push(tone(level))
  return events
}

test('konuşmanın başı ve sonu bulunur, kısa duraklama bölmez', () => {
  const [start, end] = listen([[0.001, 50], [0.1, 60], [0.001, 40], [0.1, 40], [0.001, 100]])
  expect(start).toMatch(/^başladı (5|6)\d$/)
  const frames = Number(end!.split(' ')[1])
  expect(frames).toBeGreaterThan(140 + 60)
  expect(frames).toBeLessThan(140 + 90)
})

test('tıkırtı ve sürekli uğultu söz sayılmaz', () => {
  expect(listen([[0.001, 50], [0.2, 3], [0.001, 100]])).toEqual([])
  expect(listen([[0.03, 20], [0.03, 400]])).toEqual([])
  expect(listen([[0.03, 200], [0.2, 50], [0.03, 100]])).toHaveLength(2)
})

test('asistan konuşurken hoparlörden sızan ses söz sayılmaz', () => {
  expect(listen([[0.001, 50], [0.015, 100]], true)).toEqual([])
  expect(listen([[0.001, 50], [0.1, 50], [0.001, 100]], true)).toHaveLength(2)
})
