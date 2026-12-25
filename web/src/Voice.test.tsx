import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test, vi } from 'vitest'
import { App } from './App'
import * as audio from './audio'
import { FakeServer, message } from './test/fakes'

let server: FakeServer
let played: string[]
let finish: (() => void)[]
beforeEach(() => {
  server = new FakeServer().install()
  server.voice = { voice: 'voice-fettah', speed: 1, ready: true }
  server.addChat('x', [message('u', 'user', 'soru'), message('a', 'assistant', 'Bir. İki.')])
  server.sentences = ['Bir.', 'İki.']
  played = []
  finish = []
  vi.spyOn(audio, 'openPlayer').mockReturnValue({
    play: (sound, signal) => new Promise((done) => {
      played.push(new TextDecoder().decode(sound))
      finish.push(done)
      signal.addEventListener('abort', () => done())
    }),
    pause: vi.fn(),
    resume: vi.fn(),
    close: vi.fn(),
  })
  history.replaceState(null, '', '/chats/x')
})

test('cevap cümle cümle okunur, sonraki cümle önceden hazırlanır', async () => {
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'Sesli oku' }))
  await waitFor(() => expect(played).toEqual(['Bir.']))
  expect(server.calls.filter((c) => c.includes('/speech?')).length).toBe(2)
  finish[0]!()
  await waitFor(() => expect(played).toEqual(['Bir.', 'İki.']))
  finish[1]!()
  expect(await screen.findByRole('button', { name: 'Sesli oku' })).toBeTruthy()
})

test('okuma ortasında kesilir', async () => {
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'Sesli oku' }))
  await userEvent.click(await screen.findByRole('button', { name: 'Okumayı durdur' }))
  expect(await screen.findByRole('button', { name: 'Sesli oku' })).toBeTruthy()
  await new Promise((r) => setTimeout(r, 30))
  expect(played.length).toBeLessThan(2)
})

test('süren cevap da okunabilir', async () => {
  server.messages.x = [message('u', 'user', 'soru'), { ...message('a', 'assistant', 'Bir. İk', 'running'), runId: 'r' }]
  render(<App />)
  expect(await screen.findByRole('button', { name: 'Sesli oku' })).toBeTruthy()
})

test('ses kurulu değilken düğme çıkmaz; ses ve hız seçilir', async () => {
  server.voice.ready = false
  render(<App />)
  await screen.findByText('Bir. İki.')
  await waitFor(() => expect(server.calls).toContain('GET /api/v1/voice'))
  expect(screen.queryByRole('button', { name: 'Sesli oku' })).toBeNull()
  server.voice.ready = true
  server.helpers = [{ id: 'sherpa', kind: 'voice-program', sizeBytes: 1, installed: true }, { id: 'voice-fettah', kind: 'voice', sizeBytes: 1, installed: true }, { id: 'voice-dfki', kind: 'voice', sizeBytes: 1, installed: true }]
  await userEvent.click(screen.getByRole('link', { name: 'Ses' }))
  const section = (await screen.findByRole('heading', { name: 'Sesli okuma' })).closest('section')!
  await userEvent.click(await within(section).findByRole('button', { name: 'DFKI kullan' }))
  expect(within(section).queryByRole('button', { name: 'Seslendirme programı kullan' })).toBeNull()
  await userEvent.selectOptions(within(section).getByLabelText('Okuma hızı'), '1.4')
  await waitFor(() => expect(server.voice).toEqual({ voice: 'voice-dfki', speed: 1.4, ready: true }))
})

test('sesli sohbet yeni sohbet açar, cevabı okur, bitince mikrofonu bırakır', async () => {
  server.speech.ready = true
  server.heard = 'hava nasıl'
  let hear = () => {}
  let end: (wav: Blob) => void = () => {}
  const close = vi.fn()
  vi.spyOn(audio, 'listen').mockImplementation(async (s, e) => { hear = s; end = e; return { guard: vi.fn(), close } })
  history.replaceState(null, '', '/')
  render(<App />)
  await userEvent.click(await screen.findByLabelText('Araçlar'))
  await userEvent.click(await screen.findByRole('button', { name: 'Sesli sohbet' }))
  expect(await screen.findByText('Seni dinliyorum')).toBeTruthy()
  hear()
  expect(await screen.findByText('Konuşuyorsun')).toBeTruthy()
  end(new Blob(['RIFF'], { type: 'audio/wav' }))
  await waitFor(() => expect(played).toEqual(['Bir.']))
  expect(server.bodies).toContainEqual({ content: 'hava nasıl', model: 'qwen3-vl:8b-instruct', spoken: true, tools: true })
  expect(await screen.findByRole('heading', { name: 'hava nasıl' })).toBeTruthy()
  finish[0]!()
  await waitFor(() => expect(played).toEqual(['Bir.', 'İki.']))
  await userEvent.click(screen.getByRole('button', { name: 'Sohbeti bitir' }))
  expect(close).toHaveBeenCalled()
  expect(await screen.findByRole('textbox', { name: 'Mesajın' })).toBeTruthy()
})
