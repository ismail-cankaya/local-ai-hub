import { render, screen, waitFor, within } from '@testing-library/react'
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

test('hatıra eklenir, düzenlenir ve silinir', async () => {
  open('/memory')
  await userEvent.type(await screen.findByRole('textbox', { name: 'Yeni hatıra' }), 'Kısa cevap severim{Enter}')
  const item = (await screen.findByText('Kısa cevap severim')).closest('li')!
  await userEvent.click(within(item).getByRole('button', { name: 'Düzenle' }))
  const box = screen.getByRole('textbox', { name: 'Hatıra' })
  await userEvent.clear(box)
  await userEvent.type(box, 'Uzun cevap severim{Enter}')
  await userEvent.click(within((await screen.findByText('Uzun cevap severim')).closest('li')!).getByRole('button', { name: 'Sil' }))
  await waitFor(() => expect(screen.queryByText('Uzun cevap severim')).toBeNull())
})

test('öneri sohbette sorulur, onaylanmadan hafızaya girmez', async () => {
  server.memories = [{ id: 'm1', text: "Ankara'da yaşıyor", suggested: true, createdAt: 1 }]
  server.addChat('x', [message('u', 'user', 'soru'), message('a', 'assistant', 'cevap')])
  open('/chats/x')
  const card = await screen.findByRole('region', { name: 'Hatıra önerisi' })
  expect(card.textContent).toContain("Ankara'da yaşıyor")
  await userEvent.click(within(card).getByRole('button', { name: 'Hatırla' }))
  await waitFor(() => expect(server.memories[0]!.suggested).toBe(false))
  expect(screen.queryByRole('region', { name: 'Hatıra önerisi' })).toBeNull()
})

test('reddedilen öneri silinir', async () => {
  server.memories = [{ id: 'm1', text: 'x', suggested: true, createdAt: 1 }]
  server.addChat('x', [message('u', 'user', 'soru'), message('a', 'assistant', 'cevap')])
  open('/chats/x')
  await userEvent.click(within(await screen.findByRole('region', { name: 'Hatıra önerisi' })).getByRole('button', { name: 'Hatırlama' }))
  await waitFor(() => expect(server.memories).toHaveLength(0))
})

test('hafızasız sohbet açılır', async () => {
  open('/')
  await userEvent.click(await screen.findByRole('checkbox', { name: 'Hafızasız' }))
  await userEvent.type(screen.getByRole('textbox', { name: 'Mesajın' }), 'soru{Enter}')
  await waitFor(() => expect(server.bodies).toContainEqual({ model: 'qwen3-vl:8b-instruct', memoryOff: true }))
})
