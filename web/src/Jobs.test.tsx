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
