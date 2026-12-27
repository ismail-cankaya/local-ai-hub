import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import type { Study, StudyItem } from './api'
import { App } from './App'
import { FakeServer } from './test/fakes'

let server: FakeServer
const set = (kind: Study['kind'], patch: Partial<Study> = {}): Study => ({ id: 's1', fileId: 'f1', fileName: 'biyoloji.pdf', kind, model: 'm', wanted: 2, count: 2, due: 2, dropped: 0, status: 'complete', createdAt: 1, ...patch })
const item = (n: number, patch: Partial<StudyItem> = {}): StudyItem => ({ n, question: `Soru ${n}?`, answer: `Cevap ${n}`, part: 1, label: 'sayfa 2', quote: `Alıntı ${n}.`, box: 0, dueAt: 0, ...patch })
beforeEach(() => {
  server = new FakeServer().install()
  server.files.push({ id: 'f1', name: 'not.md', size: 3, parts: 1, createdAt: 1 })
})
const open = (path: string) => {
  history.replaceState(null, '', path)
  render(<App />)
}

test('nottan set istenir ve açılır', async () => {
  server.study = { study: set('cards', { status: 'running', count: 0 }), items: [] }
  open('/study/note/f1')
  await screen.findByText('not.md')
  await userEvent.click(screen.getByRole('radio', { name: 'Çoktan seçmeli sorular' }))
  await userEvent.clear(screen.getByLabelText(/Kaç tane/))
  await userEvent.type(screen.getByLabelText(/Kaç tane/), '12')
  await userEvent.click(screen.getByRole('button', { name: 'Hazırla' }))
  await screen.findByText('Hazırlanıyor: 0 / 2')
  expect(server.bodies).toContainEqual(expect.objectContaining({ fileId: 'f1', kind: 'questions', count: 12 }))
  expect(location.pathname).toBe('/study/s1')
})

test('bilinmeyen kart sona eklenir, bilinen gider; cevabın yeri nota bağlıdır', async () => {
  server.study = { study: set('cards'), items: [item(1), item(2)] }
  open('/study/s1')
  const card = await screen.findByRole('region', { name: 'Sıradaki kart' })
  expect(within(card).queryByText('Cevap 1')).toBeNull()
  await userEvent.click(within(card).getByRole('button', { name: 'Cevabı göster' }))
  within(card).getByText('Cevap 1')
  expect(within(card).getByRole('link', { name: 'Notta aç: sayfa 2' }).getAttribute('href')).toBe(`/files/f1#part-1?${encodeURIComponent('Alıntı 1.')}`)
  await userEvent.click(within(card).getByRole('button', { name: 'Bilemedim' }))
  for (const n of [2, 1]) {
    await within(card).findByText(`Soru ${n}?`)
    await userEvent.click(within(card).getByRole('button', { name: 'Cevabı göster' }))
    await userEvent.click(within(card).getByRole('button', { name: 'Bildim' }))
  }
  await screen.findByText(/Şimdilik tekrar edilecek bir şey yok/)
  expect(server.calls.filter((c) => c.includes('/review'))).toEqual([1, 2, 1].map((n) => `POST /api/v1/studies/s1/items/${n}/review`))
  expect(server.bodies.slice(-3)).toEqual([{ known: false }, { known: true }, { known: true }])
})

test('şık seçilince doğrusu ve notun cümlesi görünür', async () => {
  server.study = { study: set('questions', { dropped: 3 }), items: [item(1, { options: ['A', 'Cevap 1', 'B', 'C'] })] }
  open('/study/s1')
  const card = await screen.findByRole('region', { name: 'Sıradaki kart' })
  screen.getByText('Nota bağlanamayan 3 madde atıldı.')
  await userEvent.click(within(card).getByRole('button', { name: 'B' }))
  within(card).getByText('Yanlış. Doğrusu: Cevap 1')
  within(card).getByText('Alıntı 1.')
  await userEvent.click(within(card).getByRole('button', { name: 'Sonraki' }))
  await waitFor(() => expect(server.bodies.at(-1)).toEqual({ known: false }))
})

test('özet cümleleri kaynağıyla açılır', async () => {
  server.study = { study: set('summary'), items: [item(1, { question: '' })] }
  open('/study/s1')
  await userEvent.click(await screen.findByText('Cevap 1'))
  expect(screen.getByRole('link', { name: 'Notta aç: sayfa 2' })).toBeTruthy()
  expect(screen.queryByRole('region', { name: 'Sıradaki kart' })).toBeNull()
})

test('not, alıntının yerinde işaretli açılır', async () => {
  open(`/files/f1#part-0?${encodeURIComponent('dosyanın')}`)
  expect((await screen.findByText('dosyanın')).tagName).toBe('MARK')
  expect(screen.getByRole('link', { name: 'Bu nottan çalış' }).getAttribute('href')).toBe('/study/note/f1')
})
