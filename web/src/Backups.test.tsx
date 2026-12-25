import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { FakeServer } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  history.replaceState(null, '', '/backups')
})

test('elle yedek alınır ve listelenir', async () => {
  render(<App />)
  expect(await screen.findByText('Henüz yedek yok.')).toBeTruthy()
  await userEvent.click(screen.getByRole('button', { name: 'Şimdi yedek al' }))
  expect((await screen.findByText('Elle alındı')).closest('li')!.textContent).toContain('5,0 MB')
  expect(screen.getByText(/C:\\veri\\backups/)).toBeTruthy()
})

test('yedeğe dönmek onay ister', async () => {
  server.backups = [{ name: 'gunluk-1.db', kind: 'gunluk', sizeBytes: 1, createdAt: 1 }]
  render(<App />)
  const li = (await screen.findByText('Günlük')).closest('li')!
  await userEvent.click(within(li).getByRole('button', { name: 'Bu yedeğe dön' }))
  expect(server.calls).not.toContain('POST /api/v1/backups/restore')
  await userEvent.click(within(li).getByRole('button', { name: 'Yedeğe dön' }))
  expect(server.bodies).toContainEqual({ name: 'gunluk-1.db' })
  expect((await screen.findByRole('status')).textContent).toContain('Yedek yükleniyor')
})

test('bozuk yedek açıklanır', async () => {
  server.backups = [{ name: 'gunluk-1.db', kind: 'gunluk', sizeBytes: 1, createdAt: 1 }]
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'Bu yedeğe dön' }))
  server.nextError = { status: 422, code: 'bad_backup' }
  await userEvent.click(screen.getByRole('button', { name: 'Yedeğe dön' }))
  expect((await screen.findByRole('alert')).textContent).toContain('Bu yedek bozuk')
})
