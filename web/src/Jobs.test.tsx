import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { fakeJob, FakeServer } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  server.addChat('c1', [])
})

const card = () => screen.findByRole('region', { name: 'Görev' })

test('görev sınırlarıyla başlar ve sohbeti açılır', async () => {
  history.replaceState(null, '', '/jobs')
  render(<App />)
  await userEvent.type(await screen.findByLabelText('Ne yapılsın?'), 'Rapor')
  await userEvent.click(screen.getByRole('button', { name: 'Görevi başlat' }))
  expect(server.bodies).toContainEqual(expect.objectContaining({ goal: 'Rapor', askPlan: true, minutes: 30, calls: 30 }))
  within(await card()).getByText('Plan onayını bekliyor')
  expect(location.pathname).toBe('/chats/c1')
})

test('plan değiştirilip onaylanır', async () => {
  server.task = fakeJob
  history.replaceState(null, '', '/chats/c1')
  render(<App />)
  await userEvent.click(within(await card()).getByRole('button', { name: 'Planı değiştir' }))
  const plan = screen.getByLabelText(/her satıra bir adım/)
  await userEvent.clear(plan)
  await userEvent.type(plan, 'Tek adım{Enter}{Enter}')
  await userEvent.click(screen.getByRole('button', { name: 'Planı onayla ve başlat' }))
  expect(server.bodies).toContainEqual({ action: 'approve', steps: ['Tek adım'] })
})

test('sınırda durunca nedenini söyler ve sorar', async () => {
  server.task = { ...fakeJob, status: 'paused', reason: 'calls', steps: [{ n: 1, title: 'Bul', status: 'done' }] }
  history.replaceState(null, '', '/chats/c1')
  render(<App />)
  const c = within(await card())
  c.getByText('30 araç çağrılık sınır doldu.')
  await userEvent.click(c.getByRole('button', { name: 'Eldekiyle bitir' }))
  await userEvent.click(c.getByRole('button', { name: 'Sürdür' }))
  expect(server.bodies.slice(-2)).toEqual([{ action: 'finish' }, { action: 'continue' }])
})

test('denetimde bulunamayan cümle gösterilir', async () => {
  server.task = { ...fakeJob, status: 'complete', review: { checked: 3, weak: ['Ay peynirdir.'] } }
  history.replaceState(null, '', '/chats/c1')
  render(<App />)
  const c = within(await card())
  c.getByText(/3 cümle denetlendi, 2 tanesi/)
  c.getByText('Ay peynirdir.')
  expect(c.queryByRole('button')).toBeNull()
})

test('görev seçilen gün ve saate kurulur', async () => {
  history.replaceState(null, '', '/jobs')
  render(<App />)
  await userEvent.type(await screen.findByLabelText('Ne yapılsın?'), 'Özet')
  await userEvent.selectOptions(screen.getByLabelText('Ne zaman?'), 'weekly')
  await userEvent.click(screen.getByLabelText('Cumartesi'))
  await userEvent.click(screen.getByLabelText('Pazar'))
  await userEvent.click(screen.getByLabelText(/baştan izin ver/))
  await userEvent.click(screen.getByRole('button', { name: 'Görevi kur' }))
  expect(server.bodies).toContainEqual({ kind: 'weekly', goal: 'Özet', model: 'qwen3-vl:8b-instruct', minutes: 30, calls: 30, allowWeb: true, minute: 480, weekdays: 0b0111110 })
})

test('kurulu görev zamanını ve atlanma nedenini gösterir, kapatılır', async () => {
  server.schedules = [{ id: 's1', kind: 'weekly', goal: 'Özet', model: 'm', minutes: 5, calls: 5, allowWeb: false, minute: 485, weekdays: 0b10, enabled: true, note: 'busy' }]
  history.replaceState(null, '', '/jobs')
  render(<App />)
  await screen.findByText('Pazartesi, saat 08:05.')
  screen.getByText(/önceki çalışma bitmediği için atlandı/)
  await userEvent.click(screen.getByLabelText('Açık'))
  expect(server.bodies).toContainEqual({ enabled: false })
})

test('kurulu görev silinmeden düzenlenir', async () => {
  const at = new Date(2030, 4, 6, 9, 30).getTime()
  server.schedules = [{ id: 's1', kind: 'once', goal: 'Özet', model: 'silinmiş', minutes: 5, calls: 6, allowWeb: true, nextAt: at, enabled: true }]
  history.replaceState(null, '', '/jobs')
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'Düzenle' }))
  const form = within(screen.getByRole('form', { name: 'Kurulu görevi düzenle' }))
  expect((form.getByLabelText('Gün ve saat') as HTMLInputElement).value).toBe('2030-05-06T09:30')
  expect(form.queryByRole('option', { name: 'Şimdi' })).toBeNull()
  await userEvent.type(form.getByLabelText('Ne yapılsın?'), ' çıkar')
  await userEvent.click(form.getByRole('button', { name: 'Kaydet' }))
  expect(server.calls).toContain('PUT /api/v1/schedules/s1')
  expect(server.bodies).toContainEqual({ kind: 'once', goal: 'Özet çıkar', model: 'silinmiş', minutes: 5, calls: 6, allowWeb: true, nextAt: at })
  await screen.findByRole('button', { name: 'Görevi başlat' })
  expect((screen.getByLabelText('Ne yapılsın?') as HTMLTextAreaElement).value).toBe('')
})

test('geç başlayan görev bunu söyler', async () => {
  server.task = { ...fakeJob, dueAt: 1_700_000_000_000, createdAt: 1_700_010_000_000 }
  history.replaceState(null, '', '/chats/c1')
  render(<App />)
  within(await card()).getByText(/için kurulmuştu/)
})

test('araştırma her zaman plan sorar, sorguların internete gideceğini söyler', async () => {
  history.replaceState(null, '', '/jobs')
  render(<App />)
  await userEvent.selectOptions(await screen.findByLabelText('Ne tür bir iş?'), 'research')
  expect(screen.queryByLabelText('Başlamadan planı bana göster')).toBeNull()
  await userEvent.type(screen.getByLabelText('Araştırma sorusu'), 'Kahve')
  await userEvent.click(screen.getByRole('button', { name: 'Araştırmayı planla' }))
  expect(server.bodies).toContainEqual(expect.objectContaining({ kind: 'research', goal: 'Kahve', askPlan: true, allowWeb: false }))
  within(await card()).getByText(/aynen internete gidecek/)
})

test('biten araştırmanın raporu panelde açılır', async () => {
  server.artifact = { id: 'a1', chatId: 'c1', title: 'Kahve', language: 'markdown', version: 1, content: '# Kahve raporu' }
  server.versions = [{ n: 1, note: '', createdAt: 1, content: '# Kahve raporu' }]
  server.task = { ...fakeJob, kind: 'research', status: 'complete', artifactId: 'a1' }
  history.replaceState(null, '', '/chats/c1')
  render(<App />)
  await userEvent.click(within(await card()).getByRole('button', { name: 'Raporu aç' }))
  await screen.findByRole('heading', { name: 'Kahve raporu' })
})
