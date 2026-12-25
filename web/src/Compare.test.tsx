import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { FakeServer } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  history.replaceState(null, '', '/compare')
})
const answer = (model: string, text: string, extra = {}) => ({ model, prompt: 'soru', text, done: true, outputTokens: 30, durationMs: 2000, ...extra })

test('iki model aynı soruyla yan yana denenir', async () => {
  render(<App />)
  await userEvent.type(await screen.findByRole('textbox', { name: 'İki modele de sorulacak soru' }), 'soru')
  server.job = { kind: 'compare', models: ['a', 'b'], running: false, cancelled: false, answers: [answer('a', 'birinci'), answer('b', 'ikinci')] }
  await waitFor(() => expect((screen.getByRole('button', { name: 'İkisine de sor' }) as HTMLButtonElement).disabled).toBe(false))
  await userEvent.click(screen.getByRole('button', { name: 'İkisine de sor' }))
  expect(server.bodies.at(-1)).toEqual({ prompt: 'soru', models: ['qwen3-vl:8b-instruct', 'qwen2.5:7b'] })
  expect(await screen.findByText('birinci')).toBeTruthy()
  expect(screen.getByText('ikinci')).toBeTruthy()
  expect(screen.getAllByText(/saniyede 15 parça/)).toHaveLength(2)
})

test('sınama sonuçları puan ve yanlış cevapla görünür', async () => {
  server.scores = [{ model: 'qwen2.5:7b', passed: 9, total: 12, outputTokens: 60, durationMs: 6000, createdAt: 1 }]
  server.job = {
    kind: 'exam', models: ['qwen2.5:7b'], running: false, cancelled: false,
    answers: [answer('qwen2.5:7b', '205', { topic: 'Hesap', questionId: 'h', passed: false }), answer('qwen2.5:7b', '29', { topic: 'Mantık', questionId: 'm', passed: true })],
  }
  render(<App />)
  expect(await screen.findByText('9 / 12')).toBeTruthy()
  expect(screen.getByText('Yanlış')).toBeTruthy()
  expect(screen.getByText('Doğru')).toBeTruthy()
  await userEvent.click(screen.getByRole('button', { name: 'Türkçe sınamayı başlat' }))
  expect(server.bodies.at(-1)).toEqual({ models: ['qwen3-vl:8b-instruct', 'qwen2.5:7b'] })
})

test('süren deneme durdurulur', async () => {
  server.job = { kind: 'exam', models: ['m'], running: true, cancelled: false, answers: [{ ...answer('m', ''), done: false }, answer('m', 'x')] }
  render(<App />)
  expect(await screen.findByText('1 / 2 cevap')).toBeTruthy()
  await userEvent.click(screen.getByRole('button', { name: 'Denemeyi durdur' }))
  expect(await screen.findByText('Deneme durduruldu, puan kaydedilmedi.')).toBeTruthy()
})
