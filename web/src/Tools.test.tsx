import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import type { ToolCall } from './api'
import { FakeEventSource, FakeServer, message } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  history.replaceState(null, '', '/chats/x')
})

const search: ToolCall = { id: 'k1', name: 'web_search', level: 'network', arguments: { query: 'hava durumu' }, status: 'waiting', createdAt: 1 }

async function running(call: ToolCall) {
  server.addChat('x', [message('u', 'user', 'hava nasıl'), { ...message('a', 'assistant', '', 'running'), runId: 'r1' }])
  render(<App />)
  await waitFor(() => expect(FakeEventSource.all.some((e) => e.url.endsWith('/runs/r1/stream'))).toBe(true))
  const es = FakeEventSource.all.find((e) => e.url.endsWith('/runs/r1/stream'))!
  act(() => es.emit('snapshot', { content: '', calls: [call] }))
  return es
}

test('onay kartı ne gideceğini gösterir ve kararı iletir', async () => {
  const es = await running({ ...search, canRemember: true })
  const card = await screen.findByRole('group', { name: "Web'de ara için izin isteniyor" })
  expect(within(card).getByText('hava durumu')).toBeTruthy()
  expect(screen.queryByText('Cevap hazırlanıyor')).toBeNull()
  expect(screen.getByRole('button', { name: 'Durdur' })).toBeTruthy()
  await userEvent.click(within(card).getByRole('button', { name: 'Bu sohbette hep izin ver' }))
  expect(server.calls).toContain('POST /api/v1/runs/r1/calls/k1')
  expect(server.bodies).toContainEqual({ decision: 'chat' })
  act(() => es.emit('state', { queued: false, calls: [{ ...search, status: 'running' }] }))
  expect(screen.queryByRole('button', { name: 'İzin ver' })).toBeNull()
  expect(screen.getByText('çalışıyor')).toBeTruthy()
})

test('dosya içeriği okunduysa kalıcı izin önerilmez, uyarı çıkar', async () => {
  await running(search)
  expect(await screen.findByText(/dosyalarından içerik girdi/)).toBeTruthy()
  expect(screen.queryByRole('button', { name: 'Bu sohbette hep izin ver' })).toBeNull()
  await userEvent.click(screen.getByRole('button', { name: 'İzin verme' }))
  expect(server.bodies).toContainEqual({ decision: 'deny' })
})

test('sınanmamış modelde uyarı çıkar, araç çağıramayan modelde açılamaz', async () => {
  server.toolScores = [{ model: 'qwen2.5:7b', passed: 6, total: 12, outputTokens: 1, durationMs: 1, createdAt: 1 }]
  server.models[0] = { name: 'eski', sizeBytes: 1 }
  history.replaceState(null, '', '/')
  render(<App />)
  const box = await screen.findByLabelText<HTMLInputElement>('Araçlar')
  await screen.findByRole('option', { name: 'eski' })
  await userEvent.selectOptions(screen.getByLabelText('Model'), 'eski')
  expect(box.disabled).toBe(true)
  await userEvent.selectOptions(screen.getByLabelText('Model'), 'qwen2.5:7b')
  await userEvent.click(box)
  expect(await screen.findByText(/12 sorunun 6 tanesini/)).toBeTruthy()
  await userEvent.type(screen.getByLabelText('Mesajın'), 'kaç eder{Enter}')
  await waitFor(() => expect(server.bodies).toContainEqual({ content: 'kaç eder', model: 'qwen2.5:7b', tools: true }))
})

test('araç kapatılır, kayıtta çağrı ve karar görünür', async () => {
  server.toolCalls = [{ ...search, status: 'denied', decision: 'deny', chatId: 'x' }]
  history.replaceState(null, '', '/tools')
  render(<App />)
  await userEvent.click(await screen.findByLabelText("Web'de ara"))
  expect(server.tools[1]!.enabled).toBe(false)
  expect(screen.getByText('izin verilmedi')).toBeTruthy()
  expect(screen.getByRole('link', { name: 'Sohbeti aç' }).getAttribute('href')).toBe('/chats/x')
})
