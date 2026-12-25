import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { parseSecrets, splitCommand } from './recipes'
import { FakeServer } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  history.replaceState(null, '', '/connections')
})

test('hazır tarif doldurulur, araç kapalı gelir ve görülen tanımla açılır', async () => {
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'Ekle: GitHub' }))
  const token = screen.getByLabelText<HTMLInputElement>(/erişim anahtarı/)
  expect(token.type).toBe('password')
  await userEvent.type(token, 'abc')
  await userEvent.click(screen.getByRole('button', { name: 'Bağlan' }))
  expect(server.bodies).toContainEqual({ name: 'GitHub', url: 'https://api.githubcopilot.com/mcp/', secrets: { Authorization: 'Bearer abc' } })
  const card = await screen.findByRole('region', { name: 'GitHub' })
  const tool = within(card).getByLabelText<HTMLInputElement>('oku')
  expect(tool.checked).toBe(false)
  await userEvent.click(tool)
  expect(server.bodies).toContainEqual({ name: 'oku', fingerprint: 'f1' })
  expect(within(card).getByLabelText<HTMLInputElement>('oku').checked).toBe(true)
})

test('kendi sunucusu eklenir, bozuk ortam satırı engeller', async () => {
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'Ekle: Başka bir MCP sunucusu' }))
  await userEvent.type(screen.getByLabelText('Ad'), 'Notlar')
  await userEvent.type(screen.getByLabelText('Komut'), 'node "C:\\Bir Klasor\\a.js" --hizli')
  await userEvent.type(screen.getByLabelText(/Ortam değişkenleri/), 'bozuk')
  const connect = screen.getByRole<HTMLButtonElement>('button', { name: 'Bağlan' })
  expect(connect.disabled).toBe(true)
  await userEvent.type(screen.getByLabelText(/Ortam değişkenleri/), '=1')
  await userEvent.click(connect)
  expect(server.bodies).toContainEqual({ name: 'Notlar', command: 'node', args: ['C:\\Bir Klasor\\a.js', '--hizli'], secrets: { bozuk: '1' } })
})

test('tanımı değişen araç uyarır, bağlantı onayla kaldırılır', async () => {
  server.connections = [{ id: 'b0', name: 'Notlar', command: 'node', enabled: true, tools: [{ name: 'oku', level: 'danger', description: 'yeni', parameters: {}, fingerprint: 'f2', enabled: false, changed: true }] }]
  render(<App />)
  expect((await screen.findByRole('alert')).textContent).toMatch(/tanımını değiştirdi/)
  await userEvent.click(screen.getByLabelText('Kullanılsın'))
  expect(server.connections[0]!.enabled).toBe(false)
  await userEvent.click(screen.getByRole('button', { name: 'Bağlantıyı kaldır' }))
  expect(server.connections).toHaveLength(1)
  await userEvent.click(screen.getByRole('button', { name: 'Evet, kaldır' }))
  expect(server.connections).toHaveLength(0)
})

test('komut ve gizli satırlar okunur', () => {
  expect(splitCommand('a  "b c" d')).toEqual(['a', 'b c', 'd'])
  expect(parseSecrets('A=1=2\n\n B = x ')).toEqual({ A: '1=2', B: 'x' })
  expect(parseSecrets('=x')).toBeNull()
})
