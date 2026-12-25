import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test, vi } from 'vitest'
import { App } from './App'
import * as mask from './mask'
import { FakeServer } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  history.replaceState(null, '', '/pictures')
})

const done = { id: 'eski', kind: 'create' as const, status: 'complete' as const, prompt: 'çayır', model: 'z-image', width: 1216, height: 832, seed: 42, imageId: 'g', durationMs: 31000, createdAt: 1 }

test('kurulu değilken yalnızca kurulum görünür', async () => {
  render(<App />)
  expect(await screen.findByText('Başlamak için programı ve bir modeli indir.')).toBeTruthy()
  expect(screen.queryByRole('button', { name: 'Görsel üret' })).toBeNull()
})

test('görsel istenir, sıra ve adım görünür, durdurulur', async () => {
  server.pictureModels = ['flux2-klein']
  render(<App />)
  await userEvent.type(await screen.findByLabelText('Görselde ne olsun?'), 'bir kedi')
  await userEvent.selectOptions(screen.getByLabelText('Biçim'), 'Dikey')
  await userEvent.click(screen.getByRole('button', { name: 'Görsel üret' }))
  expect(await screen.findByText('Ekran kartının boşalmasını bekliyor')).toBeTruthy()
  expect(server.bodies).toContainEqual({ prompt: 'bir kedi', model: '', width: 832, height: 1216, seed: 0 })
  server.pictures[0] = { ...server.pictures[0]!, status: 'running', step: 3, steps: 4 }
  expect(await screen.findByText('4 adımdan 3. adım', undefined, { timeout: 3000 })).toBeTruthy()
  await userEvent.click(screen.getByRole('button', { name: 'Durdur' }))
  expect(await screen.findByText('Durduruldu')).toBeTruthy()
})

test('eski görselin ayarları yeniden kullanılır', async () => {
  server.pictureModels = ['flux2-klein', 'z-image']
  server.pictures = [done]
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'çayır görselini aç' }))
  expect(screen.getByText('Z-Image-Turbo, 1216 × 832, tohum 42, 31 saniye')).toBeTruthy()
  await userEvent.click(screen.getByRole('button', { name: 'Bu ayarlarla yeniden' }))
  await userEvent.click(screen.getByRole('button', { name: 'Görsel üret' }))
  expect(server.bodies).toContainEqual({ prompt: 'çayır', model: 'z-image', width: 1216, height: 832, seed: 42 })
})

test('görsel onayla silinir', async () => {
  server.pictureModels = ['z-image']
  server.pictures = [done]
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'çayır görselini aç' }))
  await userEvent.click(screen.getByRole('button', { name: 'Görseli sil' }))
  expect(server.pictures).toHaveLength(1)
  await userEvent.click(screen.getByRole('button', { name: 'Sil' }))
  expect(await screen.findByRole('button', { name: 'Görsel üret' })).toBeTruthy()
  expect(server.pictures).toHaveLength(0)
})

test('yalnızca boyanan alan için düzenleme istenir', async () => {
  server.pictureModels = ['flux2-klein']
  server.pictures = [done]
  vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null)
  vi.spyOn(Element.prototype, 'setPointerCapture').mockReturnValue(undefined)
  const exported = vi.spyOn(mask, 'exportMask').mockReturnValue('secim')
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'çayır görselini aç' }))
  await userEvent.click(screen.getByRole('button', { name: 'Düzenle' }))
  await userEvent.type(screen.getByLabelText('Nasıl değişsin?'), 'kar yağsın')
  await userEvent.click(screen.getByLabelText('Yalnızca seçtiğim alan'))
  const start = screen.getByRole<HTMLButtonElement>('button', { name: 'Değiştir' })
  expect(start.disabled).toBe(true) // henüz bir yer seçilmedi
  const canvas = screen.getByLabelText('Değişecek alanı boya')
  fireEvent.pointerDown(canvas)
  fireEvent.pointerUp(canvas)
  await userEvent.click(start)
  expect(exported.mock.calls[0]![1]).toMatchObject({ width: 1216, height: 832 })
  expect(server.bodies).toContainEqual({ kind: 'edit', source: 'g', prompt: 'kar yağsın', mask: 'secim' })
  expect(await screen.findByRole('list', { name: 'Galeri' })).toBeTruthy()
})

test('düzenlemenin aslına bakılır, görsel büyütülür', async () => {
  server.pictureModels = ['flux2-klein']
  server.pictures = [{ ...done, kind: 'edit', sourceId: 'asil' }]
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'çayır görselini aç' }))
  await userEvent.click(screen.getByRole('button', { name: 'Aslını göster' }))
  expect(screen.getByAltText('Özgün görsel').getAttribute('src')).toBe('/api/v1/images/asil')
  await userEvent.click(screen.getByRole('button', { name: 'İki kat büyüt' }))
  expect(server.bodies).toContainEqual({ kind: 'upscale', source: 'g' })
})
