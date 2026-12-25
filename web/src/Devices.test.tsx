import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { FakeServer } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  history.replaceState(null, '', '/devices')
})

test('Tailscale hazır değilken sıradaki adım gösterilir', async () => {
  server.remote.tailscale = { installed: true, running: true, host: 'pc.tail1.ts.net', https: false, serving: false, funnel: false }
  render(<App />)
  expect(await screen.findByText(/HTTPS sertifikalarını aç/)).toBeTruthy()
  expect(screen.queryByRole('button', { name: 'Telefon ekle' })).toBeNull()
})

test('Serve kapalıysa çalıştırılacak komut yazar', async () => {
  server.remote.tailscale.serving = false
  render(<App />)
  expect(await screen.findByText('tailscale serve --bg 7410')).toBeTruthy()
})

test('uzaktan erişim açılır ve telefon kodu üretilir', async () => {
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'Uzaktan erişimi aç' }))
  expect(server.bodies).toContainEqual({ host: 'pc.tail1.ts.net' })
  await userEvent.click(await screen.findByRole('button', { name: 'Telefon ekle' }))
  expect(await screen.findByText('123 456')).toBeTruthy()
  expect(screen.getByRole('img', { name: 'Eşleşme QR kodu' })).toBeTruthy()
})

test('cihaz onayla iptal edilir', async () => {
  server.remote.host = 'pc.tail1.ts.net'
  server.devices = [{ id: 'd1', name: 'Telefonum', createdAt: 1, lastSeenAt: 1 }]
  render(<App />)
  const li = (await screen.findByText('Telefonum')).closest('li')!
  await userEvent.click(within(li).getByRole('button', { name: 'Erişimi kaldır' }))
  expect(server.calls).not.toContain('POST /api/v1/devices/revoke')
  await userEvent.click(within(li).getByRole('button', { name: 'Kaldır' }))
  await waitFor(() => expect(screen.queryByText('Telefonum')).toBeNull())
})

test('eşleşmemiş telefon yalnızca kod ekranını görür', async () => {
  server.session = { local: false, paired: false }
  history.replaceState(null, '', '/pair#123456')
  render(<App />)
  const code = (await screen.findByRole('textbox', { name: 'Eşleşme kodu' })) as HTMLInputElement
  expect(code.value).toBe('123456')
  await waitFor(() => expect(location.hash).toBe('')) // kod çizimden sonra adresten silinir
  expect(screen.queryByRole('navigation')).toBeNull()
  server.nextError = { status: 403, code: 'bad_code' }
  await userEvent.click(screen.getByRole('button', { name: 'Eşleştir' }))
  expect((await screen.findByRole('alert')).textContent).toContain('yeni bir kod')
  await userEvent.click(screen.getByRole('button', { name: 'Eşleştir' }))
  expect(await screen.findByRole('textbox', { name: 'Mesajın' })).toBeTruthy()
  expect(server.calls).toContain('POST /api/v1/pairing/claim')
})

test('uzak cihazda Cihazlar sayfası bağlantısı yoktur', async () => {
  server.session = { local: false, paired: true }
  history.replaceState(null, '', '/')
  render(<App />)
  await screen.findByRole('link', { name: 'Modeller' })
  expect(screen.queryByRole('link', { name: 'Cihazlar' })).toBeNull()
})

test('erişimi kaldırılan telefon eşleşme ekranına döner', async () => {
  server.session = { local: false, paired: true }
  history.replaceState(null, '', '/')
  render(<App />)
  await screen.findByRole('option', { name: /qwen2.5:7b/ })
  server.session = { local: false, paired: false }
  server.nextError = { status: 401, code: 'unpaired' }
  await userEvent.type(await screen.findByRole('textbox', { name: 'Mesajın' }), 'a{Enter}')
  expect(await screen.findByRole('textbox', { name: 'Eşleşme kodu' })).toBeTruthy()
})
