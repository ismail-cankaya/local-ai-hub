import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { FakeServer } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  history.replaceState(null, '', '/update')
})

test('yeni sürüm yalnızca istenince sorulur ve kurulur', async () => {
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'Yeni sürümü denetle' }))
  expect(await screen.findByText('Sürüm 6.4.0 yayımlanmış.')).toBeTruthy()
  expect(server.calls).not.toContain('POST /api/v1/update/install')
  await userEvent.click(screen.getByRole('button', { name: 'İndir ve kur' }))
  expect((await screen.findByRole('status')).textContent).toBe('İndiriliyor: 5 MB / 20 MB')
  server.update = { ...server.update, phase: '', failed: { version: '6.4.0', at: 1 } }
  expect(await screen.findByText(/Sürüm 6.4.0 açılamadı/, undefined, { timeout: 4000 })).toBeTruthy()
})

test('kendini güncelleyemeyen program bunu söyler', async () => {
  server.update.enabled = false
  render(<App />)
  expect(await screen.findByText(/güncelleme anahtarı olmadan derlenmiş/)).toBeTruthy()
  expect(screen.queryByRole('button', { name: 'Yeni sürümü denetle' })).toBeNull()
})

test('yayımlanmış sürüm yoksa söylenir', async () => {
  render(<App />)
  const check = await screen.findByRole('button', { name: 'Yeni sürümü denetle' })
  await screen.findByText(/Ollama .* çalışıyor/)
  server.nextError = { status: 409, code: 'update_none' }
  await userEvent.click(check)
  expect((await screen.findByRole('alert')).textContent).toBe('Henüz yayımlanmış sürüm yok.')
})
