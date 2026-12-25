import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { FakeServer, message } from './test/fakes'

let server: FakeServer
const project = { id: 'p1', name: 'Tez', instructions: 'Kısa yaz', model: 'qwen2.5:7b', collectionId: 'k1' }
beforeEach(() => {
  server = new FakeServer().install()
})
const open = (path: string) => {
  history.replaceState(null, '', path)
  render(<App />)
}

test('kalıptan proje kurulur ve sayfası açılır', async () => {
  open('/projects')
  await userEvent.click(await screen.findByRole('button', { name: 'Yeni proje' }))
  await userEvent.type(screen.getByRole('textbox', { name: 'Projenin adı' }), 'Fizik')
  await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Kalıp' }), 'Ders')
  expect((screen.getByRole('textbox', { name: 'Projenin talimatı' }) as HTMLTextAreaElement).value).toContain('sına')
  await userEvent.click(screen.getByRole('button', { name: 'Projeyi kaydet' }))
  expect(await screen.findByRole('heading', { name: 'Fizik', level: 1 })).toBeTruthy()
})

test('projede başlatılan sohbet projeye ve modeline bağlanır', async () => {
  server.projects = [project]
  open('/projects/p1')
  await userEvent.click(await screen.findByRole('button', { name: 'Bu projede sohbet başlat' }))
  await userEvent.type(await screen.findByRole('textbox', { name: 'Mesajın' }), 'soru{Enter}')
  await waitFor(() => expect(server.bodies).toContainEqual({ model: 'qwen2.5:7b', projectId: 'p1' }))
})

test('proje sayfası sohbetlerini gösterir, sohbet projeye taşınır', async () => {
  server.projects = [project]
  server.addChat('x', [message('u', 'user', 'eski sohbet'), message('a', 'assistant', 'cevap')])
  open('/chats/x')
  await userEvent.click(await screen.findByRole('button', { name: 'Sohbeti düzenle' }))
  await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Proje' }), 'Tez')
  await userEvent.click(screen.getByRole('button', { name: 'Kaydet' }))
  await waitFor(() => expect(server.chats[0]!.projectId).toBe('p1'))
  await userEvent.click(screen.getByRole('link', { name: 'Projeler' }))
  await userEvent.click(await screen.findByRole('link', { name: 'Tez' }))
  expect(await screen.findByRole('main')).toBeTruthy()
  await waitFor(() => expect(screen.getAllByRole('link', { name: 'eski sohbet' })).toHaveLength(2))
})

test('proje onayla silinir', async () => {
  server.projects = [project]
  open('/projects/p1')
  await userEvent.click(await screen.findByRole('button', { name: 'Projeyi sil' }))
  expect(screen.getByText(/Sohbetleri listede kalır/)).toBeTruthy()
  await userEvent.click(screen.getByRole('button', { name: 'Sil' }))
  await waitFor(() => expect(location.pathname).toBe('/projects'))
  expect(server.projects).toHaveLength(0)
})
