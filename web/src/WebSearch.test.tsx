import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { FakeServer, message } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
})
const open = (path: string) => {
  history.replaceState(null, '', path)
  render(<App />)
}

test('sağlayıcı seçilmemişken arama işareti çıkmaz', async () => {
  open('/')
  await screen.findByRole('textbox', { name: 'Mesajın' })
  await waitFor(() => expect(server.calls).toContain('GET /api/v1/web-search'))
  expect(screen.queryByRole('checkbox', { name: "Web'de ara" })).toBeNull()
})

test('Tavily anahtarı kaydedilir ve ekranda kalmaz', async () => {
  open('/web-search')
  await userEvent.click(await screen.findByRole('radio', { name: /Tavily/ }))
  const key = screen.getByLabelText('Tavily anahtarı') as HTMLInputElement
  expect(key.type).toBe('password')
  await userEvent.type(key, 'tvly-1')
  await userEvent.click(screen.getByRole('button', { name: 'Kaydet' }))
  expect(await screen.findByText('Web araması açık.')).toBeTruthy()
  expect((screen.getByLabelText('Tavily anahtarı') as HTMLInputElement).value).toBe('')
  expect(server.bodies).toContainEqual({ provider: 'tavily', key: 'tvly-1' })
})

test('işaretlenen soru aranır, işaret sonraki soruya kalmaz', async () => {
  server.search = { provider: 'tavily', hasKey: true, ready: true }
  open('/')
  const box = await screen.findByRole('checkbox', { name: "Web'de ara" })
  await userEvent.click(box)
  await userEvent.type(screen.getByRole('textbox', { name: 'Mesajın' }), 'dolar{Enter}')
  await waitFor(() => expect(server.bodies).toContainEqual({ content: 'dolar', model: 'qwen3-vl:8b-instruct', web: true }))
  await waitFor(() => expect((screen.getByRole('checkbox', { name: "Web'de ara" }) as HTMLInputElement).checked).toBe(false))
})

test('bağlantı içeren soruda sağlayıcı seçilmemiş olsa da sayfa açtırılabilir', async () => {
  open('/')
  await userEvent.type(await screen.findByRole('textbox', { name: 'Mesajın' }), 'özetle https://a.example/x')
  await userEvent.click(screen.getByRole('checkbox', { name: 'Bağlantıyı aç' }))
  await userEvent.type(screen.getByRole('textbox', { name: 'Mesajın' }), '{Enter}')
  await waitFor(() => expect(server.bodies).toContainEqual({ content: 'özetle https://a.example/x', model: 'qwen3-vl:8b-instruct', web: true }))
})

test('cevap giden sorguyu ve sayfa bağlantısını gösterir', async () => {
  server.addChat('x', [
    message('u', 'user', 'dolar'),
    { ...message('a', 'assistant', 'Dolar 41 lira [1]'), searchQuery: 'dolar kuru', sources: [{ n: 1, fileId: '', name: 'Banka', label: 'banka.example', text: 'Dolar 41', url: 'https://banka.example/kur' }] },
  ])
  open('/chats/x')
  expect(await screen.findByText('Web’de arandı: “dolar kuru”')).toBeTruthy()
  await userEvent.click(screen.getByRole('button', { name: 'Banka, banka.example' }))
  expect((screen.getByRole('link', { name: 'Sayfayı aç' }) as HTMLAnchorElement).href).toBe('https://banka.example/kur')
})
