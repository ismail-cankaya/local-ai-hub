import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { FakeEventSource, FakeServer, message } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
})
const pdf = () => new File(['abc'], 'ders.pdf', { type: 'application/pdf' })
const ready = async () => {
  render(<App />)
  await screen.findByRole('option', { name: /qwen2.5:7b/ })
  return screen.getByRole('textbox', { name: 'Mesajın' })
}

test('seçilen dosya yüklenir ve mesajla gider', async () => {
  const box = await ready()
  await userEvent.upload(screen.getByLabelText('Dosya ekle'), pdf())
  expect(await screen.findByRole('button', { name: 'ders.pdf dosyasını çıkar' })).toBeTruthy()
  expect(server.bodies).toContainEqual({ name: 'ders.pdf', data: 'YWJj' })
  await userEvent.type(box, 'özetle{Enter}')
  await waitFor(() => expect(server.bodies).toContainEqual({ content: 'özetle', model: 'qwen3-vl:8b-instruct', files: ['file1'] }))
})

test('okunamayan dosyanın nedeni söylenir', async () => {
  const box = await ready()
  server.nextError = { status: 400, code: 'file_no_text' }
  fireEvent.drop(box, { dataTransfer: { files: [pdf()] } })
  expect((await screen.findByRole('alert')).textContent).toContain('taranmış')
  expect(screen.queryByRole('button', { name: /dosyasını çıkar/ })).toBeNull()
})

test('uzun belge okunurken ilerleme görünür', async () => {
  server.addChat('x', [message('u', 'user', 'soru'), { ...message('a', 'assistant', '', 'running'), runId: 'r' }])
  history.replaceState(null, '', '/chats/x')
  render(<App />)
  await waitFor(() => expect(FakeEventSource.all.some((e) => e.url.endsWith('/runs/r/stream'))).toBe(true))
  const stream = FakeEventSource.all.findLast((e) => e.url.endsWith('/runs/r/stream'))!
  stream.emit('snapshot', { content: '', queued: false, reading: { done: 2, total: 8 } })
  expect(await screen.findByText('Belge okunuyor: 8 parçanın 3. parçası')).toBeTruthy()
  stream.emit('delta', { text: 'cevap' })
  expect(await screen.findByText('cevap')).toBeTruthy()
})

test('sorunun dosyası açılır ve bölümleri görünür', async () => {
  const file = { id: 'f', name: 'ders.pdf', size: 3, parts: 1, createdAt: 1 }
  server.files = [file]
  server.addChat('x', [{ ...message('u', 'user', 'soru'), files: [file] }, message('a', 'assistant', 'cevap')])
  history.replaceState(null, '', '/chats/x')
  render(<App />)
  await userEvent.click(await screen.findByRole('link', { name: 'ders.pdf' }))
  expect(await screen.findByRole('heading', { name: 'ders.pdf' })).toBeTruthy()
  expect(screen.getByRole('heading', { name: 'sayfa 1' })).toBeTruthy()
  expect(screen.getByText('dosyanın metni')).toBeTruthy()
})
