import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { FakeServer } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  history.replaceState(null, '', '/pictures')
})

const done = { id: 'eski', status: 'complete' as const, prompt: 'çayır', model: 'z-image', width: 1216, height: 832, seed: 42, imageId: 'g', durationMs: 31000, createdAt: 1 }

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
