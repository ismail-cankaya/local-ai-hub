import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import type { Person } from './api'
import { App } from './App'
import { FakeServer } from './test/fakes'

const guest: Person = { id: 'u1', name: 'Misafir', role: 'guest', models: [], dailyLimit: 5, expiresAt: Date.now() + 3 * 86_400_000, usedToday: 2 }
let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
})
const open = (path: string) => {
  history.replaceState(null, '', path)
  render(<App />)
}

test('misafir eklenir, süresi sorulur', async () => {
  open('/users')
  await userEvent.click(await screen.findByRole('button', { name: 'Kişi ekle' }))
  await userEvent.type(screen.getByLabelText('Ad'), 'Deniz')
  await userEvent.selectOptions(screen.getByLabelText('Yetki'), 'Misafir')
  await userEvent.click(screen.getByRole('button', { name: 'Kaydet' }))
  expect(server.bodies).toContainEqual({ name: 'Deniz', role: 'guest', dailyLimit: 0, models: [], days: 1 })
  await screen.findByRole('heading', { name: 'Deniz' })
})

test('düzenlemek süreyi uzatmaz, silmek iki adımdır', async () => {
  server.people.push(guest)
  open('/users')
  await screen.findByText(/Bugün 2 \/ 5 üretim/)
  await userEvent.click(screen.getByRole('button', { name: 'Düzenle' }))
  await userEvent.click(screen.getByRole('button', { name: 'Kaydet' }))
  expect(server.bodies).toContainEqual({ id: 'u1', name: 'Misafir', role: 'guest', dailyLimit: 5, models: [] })
  await userEvent.click(await screen.findByRole('button', { name: 'Verisiyle birlikte sil' }))
  await screen.findByText(/kalıcı olarak silinecek/)
  await userEvent.click(screen.getByRole('button', { name: 'Kalıcı olarak sil' }))
  await screen.findByText('Senden başka kimse yok.')
})

test('misafir yalnızca sohbet görür', async () => {
  server.session = { local: false, paired: true, user: guest }
  open('/')
  await screen.findByLabelText('Dosya ekle')
  expect(screen.queryByRole('link', { name: 'Projeler' })).toBeNull()
  expect(screen.queryByRole('link', { name: 'Modeller' })).toBeNull()
  expect(screen.queryByText('Araçlar')).toBeNull()
})

test('süresi dolan kişi bunu öğrenir', async () => {
  server.session = { local: false, paired: true, expired: true, user: guest }
  open('/')
  await screen.findByRole('heading', { name: 'Erişim süren doldu' })
})

test('sohbet paylaşılır, kapatılır; paylaşılan sayfa eşleşme istemez', async () => {
  server.addChat('c1', [{ id: 'm1', role: 'user', content: 'soru?', status: 'complete', createdAt: 0 }, { id: 'm2', role: 'assistant', content: 'cevap', status: 'complete', createdAt: 0 }])
  open('/chats/c1')
  await userEvent.click(await screen.findByRole('button', { name: 'Sohbeti düzenle' }))
  await userEvent.click(screen.getByRole('button', { name: 'Paylaşım adresi oluştur' }))
  expect(await screen.findByDisplayValue('https://pc.tail1.ts.net/shared/ABC')).toBeTruthy()
  await userEvent.click(await screen.findByRole('button', { name: 'Paylaşımı kapat' }))
  expect(server.shares).toEqual([])
})

test('paylaşılan sayfa', async () => {
  server.session = { local: false, paired: false }
  server.shares = [{ id: 's', chatId: 'c1', title: 'x', createdAt: 0, expiresAt: 0 }]
  open('/shared/ABC')
  const page = within(await screen.findByRole('main'))
  page.getByRole('heading', { name: 'Gezi' })
  page.getByText('cevap')
  expect(screen.queryByRole('navigation')).toBeNull()
})
