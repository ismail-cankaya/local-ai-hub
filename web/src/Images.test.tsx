import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test, vi } from 'vitest'
import { App } from './App'
import { shrink } from './image'
import { FakeServer, message } from './test/fakes'

vi.mock('./image', () => ({ shrink: vi.fn(async (f: File) => `kucuk-${f.name}`) }))

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
})
const png = (name: string) => new File(['x'], name, { type: 'image/png' })
const ready = async () => {
  render(<App />)
  await screen.findByRole('option', { name: /qwen2.5:7b/ })
  return screen.getByRole('textbox', { name: 'Mesajın' })
}

test('yapıştırılan görsel küçültülür ve mesajla gider', async () => {
  const box = await ready()
  fireEvent.paste(box, { clipboardData: { files: [png('a.png')] } })
  expect(await screen.findByRole('img', { name: 'Eklenen görsel' })).toBeTruthy()
  expect(server.bodies).toContainEqual({ data: 'kucuk-a.png' })
  await userEvent.type(box, 'bu ne{Enter}')
  await waitFor(() => expect(server.bodies).toContainEqual({ content: 'bu ne', model: 'qwen3-vl:8b-instruct', images: ['img1'] }))
  await waitFor(() => expect(screen.queryByRole('img', { name: 'Eklenen görsel' })).toBeNull())
})

test('sürüklenen ve seçilen görseller eklenir, biri çıkarılır', async () => {
  const box = await ready()
  fireEvent.drop(box, { dataTransfer: { files: [png('a.png'), new File(['x'], 'b.txt', { type: 'text/plain' })] } })
  await screen.findByRole('img', { name: 'Eklenen görsel' })
  await waitFor(() => expect((screen.getByLabelText('Görsel ekle') as HTMLInputElement).disabled).toBe(false))
  await userEvent.upload(screen.getByLabelText('Görsel ekle'), png('c.png'))
  await waitFor(() => expect(screen.getAllByRole('img', { name: 'Eklenen görsel' })).toHaveLength(2))
  await userEvent.click(screen.getAllByRole('button', { name: 'Görseli çıkar' })[0]!)
  expect(screen.getAllByRole('img', { name: 'Eklenen görsel' })).toHaveLength(1)
})

test('açılamayan dosya söylenir', async () => {
  vi.mocked(shrink).mockRejectedValueOnce(new Error('bozuk'))
  const box = await ready()
  fireEvent.paste(box, { clipboardData: { files: [png('a.png')] } })
  expect((await screen.findByRole('alert')).textContent).toContain('Bu görsel açılamadı')
})

test('sorunun görselleri sohbette görünür', async () => {
  server.addChat('x', [{ ...message('u', 'user', 'bu ne'), images: [{ id: 'g', width: 10, height: 20 }] }, message('a', 'assistant', 'kedi')])
  history.replaceState(null, '', '/chats/x')
  render(<App />)
  const img = await screen.findByRole('img', { name: 'Soruya eklenen görsel' })
  expect(img.getAttribute('src')).toBe('/api/v1/images/g')
})
