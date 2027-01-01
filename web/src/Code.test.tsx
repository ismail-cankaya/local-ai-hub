import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import type { WorkspaceState } from './api'
import { App } from './App'
import { FakeServer } from './test/fakes'

const workspace: WorkspaceState = {
  id: 'w1', chatId: 'c1', title: 'site', folder: 'D:\\site', setup: '', test: 'npm test', skipped: 2, setupState: { status: '' },
  changes: [
    { path: 'a.ts', kind: 'changed', hash: 'h1', added: 1, removed: 1, lines: [{ op: '-', text: 'eski' }, { op: '+', text: 'yeni' }] },
    { path: 'b.ts', kind: 'added', hash: 'h2', added: 1, removed: 0, lines: [{ op: '+', text: 'b' }] },
  ],
}
let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  server.addChat('c1', [])
  server.workspace = workspace
  history.replaceState(null, '', '/chats/c1')
})
const card = async () => within(await screen.findByRole('region', { name: 'Değişiklikler' }))

test('yalnızca seçilen dosya, görülen özetiyle yazılır', async () => {
  render(<App />)
  const c = await card()
  c.getByText('-eski', { exact: false })
  await userEvent.click(c.getByLabelText('b.ts dosyasını seç'))
  await userEvent.click(c.getByRole('button', { name: 'Seçili 1 dosyayı klasöre yaz' }))
  expect(server.bodies).toContainEqual({ files: [{ path: 'a.ts', hash: 'h1' }] })
  await c.findByText('1 dosya klasöre yazıldı.')
})

test('dosya bu arada değiştiyse söyler', async () => {
  server.moved = true
  render(<App />)
  const c = await card()
  await userEvent.click(c.getByRole('button', { name: /klasöre yaz/ }))
  await c.findByText(/Hiçbir dosya yazılmadı/)
  c.getByText('2 dosya onayını bekliyor')
})

test('klasör seçilip çalışma açılır, ortam kurulur', async () => {
  history.replaceState(null, '', '/code')
  render(<App />)
  await userEvent.click(await screen.findByLabelText('Go'))
  await userEvent.click(screen.getByRole('button', { name: 'Ortamı kur' }))
  expect(server.bodies).toContainEqual({ languages: ['go'] })
  await screen.findByText(/^Kuruluyor/)
  await userEvent.type(screen.getByLabelText('Proje klasörü'), '"D:\\site"')
  await userEvent.click(screen.getByRole('button', { name: 'Kopyala ve başla' }))
  expect(server.bodies).toContainEqual(expect.objectContaining({ folder: 'D:\\site' }))
  await card()
})

test('asıl klasördeki yenilikler alınır, çakışan dosya söylenir', async () => {
  server.workspace = { ...workspace, behind: 3, clashes: ['a.ts'] }
  render(<App />)
  const c = await card()
  c.getByText(/^Hem asıl klasörde hem kopyada değişen dosyalar: a\.ts\./)
  await userEvent.click(c.getByRole('button', { name: 'Yenilikleri kopyaya al' }))
  await c.findByText('3 dosya kopyada yenilendi.')
  expect(server.calls).toContain('POST /api/v1/workspaces/w1/refresh')
  expect(c.queryByRole('button', { name: 'Yenilikleri kopyaya al' })).toBeNull()
  c.getByText('2 dosya onayını bekliyor')
})
