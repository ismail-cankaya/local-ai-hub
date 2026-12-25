import { act, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test, vi } from 'vitest'
import { App } from './App'
import { FakeEventSource, FakeServer, message } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
})

const box = () => screen.findByRole('textbox', { name: 'Mesajın' })
const stream = async () => {
  const runs = () => FakeEventSource.all.filter((e) => e.url.includes('/runs/'))
  await waitFor(() => expect(runs().length).toBeGreaterThan(0))
  return runs().at(-1)!
}
const ready = () => screen.findByRole('option', { name: /qwen2.5:7b/ })

test('ilk mesaj sohbet açar ve cevap akar', async () => {
  render(<App />)
  await ready()
  await userEvent.type(await box(), 'Merhaba{Enter}')
  const es = await stream()
  expect(location.pathname).toMatch(/^\/chats\/c/)
  act(() => {
    es.emit('snapshot', { content: 'Se' })
    es.emit('delta', { text: 'lam' })
  })
  expect(await screen.findByText('Selam')).toBeTruthy()
  act(() => es.emit('done', { status: 'complete' }))
  expect(await screen.findByRole('button', { name: 'Yeniden üret' })).toBeTruthy()
  expect(es.readyState).toBe(FakeEventSource.CLOSED)
  expect(((await box()) as HTMLTextAreaElement).value).toBe('')
})

test('sayfa yenilenince süren cevap devam eder', async () => {
  server.addChat('x', [message('u', 'user', 'soru'), { ...message('a', 'assistant', 'yar', 'running'), runId: 'r9' }])
  history.replaceState(null, '', '/chats/x')
  render(<App />)
  const es = await stream()
  expect(es.url).toBe('/api/v1/runs/r9/stream')
  act(() => es.emit('snapshot', { content: 'yarım metin' }))
  expect(await screen.findByText('yarım metin')).toBeTruthy()
})

test('yeniden bağlanınca metin yinelenmez', async () => {
  server.addChat('x', [message('u', 'user', 'soru'), { ...message('a', 'assistant', '', 'running'), runId: 'r' }])
  history.replaceState(null, '', '/chats/x')
  render(<App />)
  const es = await stream()
  act(() => {
    es.emit('snapshot', { content: '' })
    es.emit('delta', { text: 'bir ' })
    es.emit('snapshot', { content: 'bir iki' })
  })
  expect(await screen.findByText('bir iki')).toBeTruthy()
})

test('durdurma isteği gider, yarım cevap işaretlenir', async () => {
  server.addChat('x', [message('u', 'user', 'soru'), { ...message('a', 'assistant', 'yarım', 'running'), runId: 'r5' }])
  history.replaceState(null, '', '/chats/x')
  render(<App />)
  const es = await stream()
  await userEvent.click(await screen.findByRole('button', { name: 'Durdur' }))
  expect(server.calls).toContain('POST /api/v1/runs/r5/cancel')
  act(() => es.emit('done', { status: 'cancelled' }))
  expect(await screen.findByText('Cevabı durdurdun.')).toBeTruthy()
})

test('yeniden üretme son cevabı değiştirir', async () => {
  server.addChat('x', [message('u', 'user', 'soru'), message('a', 'assistant', 'eski cevap')])
  history.replaceState(null, '', '/chats/x')
  render(<App />)
  await screen.findByText('eski cevap')
  await ready()
  await userEvent.click(screen.getByRole('button', { name: 'Yeniden üret' }))
  expect(server.calls).toContain('POST /api/v1/chats/x/messages/a/regenerate')
  await waitFor(() => expect(screen.queryByText('eski cevap')).toBeNull())
})

test('Ollama kapalıyken ne yapılacağı yazar ve gönderme kapanır', async () => {
  server.engine = { ...server.engine, ok: false, errorCode: 'engine_unavailable' }
  render(<App />)
  expect((await screen.findByRole('alert')).textContent).toContain('Ollama uygulamasını aç')
  await userEvent.type(await box(), 'a')
  expect((screen.getByRole('button', { name: 'Gönder' }) as HTMLButtonElement).disabled).toBe(true)
})

test('gönderme başarısız olursa yazılan metin kaybolmaz', async () => {
  render(<App />)
  await ready()
  server.nextError = { status: 400, code: 'message_too_long' }
  await userEvent.type(await box(), 'uzun{Enter}')
  expect((await screen.findByRole('alert')).textContent).toContain('uzun')
  expect(((await box()) as HTMLTextAreaElement).value).toBe('uzun')
})

test('kod bloğu biçimlenir, uzaktaki görsel yüklenmez', async () => {
  server.addChat('x', [message('u', 'user', 'soru'), message('a', 'assistant', '```js\nconst a = 1\n```\n\n![resim](https://izleyici.example/p.png)')])
  history.replaceState(null, '', '/chats/x')
  const { container } = render(<App />)
  await screen.findByRole('button', { name: 'Kodu kopyala' })
  expect(container.querySelector('pre code .hljs-keyword')?.textContent).toBe('const')
  expect(container.querySelector('img')).toBeNull()
})

test('olmayan sohbet açıkça söylenir', async () => {
  history.replaceState(null, '', '/chats/yok')
  render(<App />)
  expect(await screen.findByText('Bu sohbet bulunamadı.')).toBeTruthy()
})

test('sırada bekleyen cevap söylenir', async () => {
  server.addChat('x', [message('u', 'user', 'soru'), { ...message('a', 'assistant', '', 'running'), runId: 'r' }])
  history.replaceState(null, '', '/chats/x')
  render(<App />)
  const es = await stream()
  act(() => es.emit('snapshot', { content: '', queued: true }))
  expect(await screen.findByText(/Sırada/)).toBeTruthy()
  act(() => es.emit('state', { queued: false }))
  expect(await screen.findByText('Cevap hazırlanıyor')).toBeTruthy()
})

test('başka cihazda eklenen mesaj ve sohbet kendiliğinden görünür', async () => {
  server.addChat('x', [message('u', 'user', 'soru'), message('a', 'assistant', 'cevap')])
  history.replaceState(null, '', '/chats/x')
  render(<App />)
  await screen.findByText('cevap')
  server.messages.x!.push(message('u2', 'user', 'telefondan soru'), { ...message('a2', 'assistant', '', 'running'), runId: 'r2' })
  server.addChat('y', [message('u3', 'user', 'yeni sohbet')])
  const events = await waitFor(() => {
    const es = FakeEventSource.all.find((e) => e.url.endsWith('/events'))
    expect(es).toBeTruthy()
    return es!
  })
  act(() => events.emit('change', { seq: 1, kind: 'chat', id: 'x' }))
  expect(await screen.findByRole('heading', { name: 'telefondan soru' })).toBeTruthy()
  expect(await screen.findByRole('link', { name: 'yeni sohbet' })).toBeTruthy()
  expect((await stream()).url).toContain('r2')
})

test('gizli sekme eşitleme bağlantısını bırakır, dönünce yeniler', async () => {
  const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
  render(<App />)
  await ready()
  const events = () => FakeEventSource.all.filter((e) => e.url.endsWith('/events'))
  await waitFor(() => expect(events()).toHaveLength(1))
  hidden.mockReturnValue(true)
  act(() => void document.dispatchEvent(new Event('visibilitychange')))
  expect(events()[0]!.readyState).toBe(FakeEventSource.CLOSED)
  server.addChat('z', [message('u', 'user', 'gizliyken gelen')])
  hidden.mockReturnValue(false)
  act(() => void document.dispatchEvent(new Event('visibilitychange')))
  expect(await screen.findByRole('link', { name: 'gizliyken gelen' })).toBeTruthy()
  expect(events()).toHaveLength(2)
})
