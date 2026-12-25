import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test, vi } from 'vitest'
import { App } from './App'
import * as audio from './audio'
import { FakeServer } from './test/fakes'

const wav = new Blob(['RIFF'], { type: 'audio/wav' })
let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  vi.restoreAllMocks()
  vi.spyOn(audio, 'record').mockResolvedValue({ stop: () => Promise.resolve(wav), cancel: vi.fn() })
  vi.spyOn(audio, 'toWav').mockResolvedValue(wav)
})
const open = (path: string) => {
  history.replaceState(null, '', path)
  render(<App />)
}
const box = () => screen.findByRole('textbox', { name: 'Mesajın' }) as Promise<HTMLTextAreaElement>

test('konuşma yazıya dökülüp soruya eklenir, kendiliğinden gönderilmez', async () => {
  server.speech.ready = true
  server.heard = 'hava nasıl'
  open('/')
  await userEvent.type(await box(), 'Yarın')
  await userEvent.click(await screen.findByRole('button', { name: 'Sesle yaz' }))
  expect(await screen.findByText('Dinliyor 0:00')).toBeTruthy()
  await userEvent.click(screen.getByRole('button', { name: 'Yazıya dök' }))
  await waitFor(async () => expect((await box()).value).toBe('Yarın hava nasıl'))
  expect(server.calls.some((c) => c.includes('/messages'))).toBe(false)
})

test('mikrofon izni yoksa nedeni söylenir', async () => {
  server.speech.ready = true
  vi.spyOn(audio, 'record').mockRejectedValue(new DOMException('', 'NotAllowedError'))
  open('/')
  await userEvent.click(await screen.findByRole('button', { name: 'Sesle yaz' }))
  expect((await screen.findByRole('alert')).textContent).toContain('Mikrofon')
})

test('program kurulu değilken düğme çıkmaz', async () => {
  open('/')
  await box()
  await waitFor(() => expect(server.calls).toContain('GET /api/v1/speech'))
  expect(screen.queryByRole('button', { name: 'Sesle yaz' })).toBeNull()
})

test('ses dosyası yazıya dökülüp belge olarak eklenir', async () => {
  server.speech.ready = true
  server.heard = 'toplantı notu'
  open('/')
  await box()
  await userEvent.upload(screen.getByLabelText('Dosya ekle'), new File(['x'], 'toplantı.m4a', { type: 'audio/mp4' }))
  expect(await screen.findByText('toplantı.m4a.txt')).toBeTruthy()
})

test('kurulum onayla başlar, modeller kayıtla karşılaştırılır', async () => {
  open('/speech')
  await userEvent.click(await screen.findByRole('button', { name: 'Whisper large-v3-turbo indir' }))
  expect(await screen.findByRole('progressbar', { name: 'Whisper large-v3-turbo' })).toBeTruthy()
  server.helpers = server.helpers.map((h) => ({ ...h, installed: true }))
  server.helperDownloads = []
  server.speech.ready = true
  await screen.findByText('Sesle yazma açık.', undefined, { timeout: 3000 })
  await userEvent.click(screen.getByRole('button', { name: '1. cümleyi oku' }))
  await userEvent.click(await screen.findByRole('button', { name: 'Kaydet' }))
  expect(await screen.findByText('Kayıtlı')).toBeTruthy()
  await userEvent.click(screen.getByRole('button', { name: 'Modelleri karşılaştır' }))
  expect(await screen.findByText('%12,5')).toBeTruthy()
})

test('ses 16 kHz tek kanallı WAV olur', async () => {
  const bytes = new DataView(await audio.encodeWav([new Float32Array([1, 0]), new Float32Array([0, 0])]).arrayBuffer())
  expect(bytes.byteLength).toBe(48)
  expect(bytes.getUint32(24, true)).toBe(16000)
  expect(bytes.getInt16(44, true)).toBe(16383)
})
