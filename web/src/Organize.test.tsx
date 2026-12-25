import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { FakeEventSource, FakeServer, message } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  server.addChat('x', [message('u', 'user', 'zürafa sorusu'), message('a', 'assistant', 'cevap')])
  server.addChat('y', [message('u2', 'user', 'fil sorusu'), message('a2', 'assistant', 'başka cevap')])
})
const openChat = async (id = 'x') => {
  history.replaceState(null, '', `/chats/${id}`)
  render(<App />)
  await screen.findByRole('option', { name: /qwen2.5:7b/ })
  await screen.findByRole('article')
}
const openMenu = async () => {
  await openChat()
  await userEvent.click(await screen.findByRole('button', { name: 'Sohbeti düzenle' }))
}

test('arama sonucu alıntıyla gelir, arama silinince liste döner', async () => {
  render(<App />)
  const input = await screen.findByRole('searchbox', { name: 'Sohbetlerde ara' })
  await userEvent.type(input, 'zürafa')
  const hit = await screen.findByRole('link', { name: /zürafa geçen yer/ })
  expect(hit.getAttribute('href')).toBe('/chats/x')
  expect(screen.queryByRole('link', { name: /fil sorusu/ })).toBeNull()
  await userEvent.clear(input)
  expect(await screen.findByRole('link', { name: 'fil sorusu' })).toBeTruthy()
})

test('sonuç yoksa söylenir', async () => {
  render(<App />)
  await userEvent.type(await screen.findByRole('searchbox', { name: 'Sohbetlerde ara' }), 'yok')
  expect(await screen.findByText('Bu kelimeyle sohbet bulunamadı.')).toBeTruthy()
})

test('ad değişir, sohbet sabitlenir ve etiketlenir', async () => {
  await openMenu()
  const title = screen.getByRole('textbox', { name: 'Sohbetin adı' })
  await userEvent.clear(title)
  await userEvent.type(title, 'Hayvanlar')
  await userEvent.type(screen.getByRole('textbox', { name: 'Etiketler' }), 'doğa, okul')
  await userEvent.click(screen.getByRole('checkbox', { name: 'Listenin başına sabitle' }))
  await userEvent.click(screen.getByRole('button', { name: 'Kaydet' }))
  expect(server.bodies).toContainEqual({ title: 'Hayvanlar', pinned: true, folderId: '', tags: ['doğa', 'okul'] })
  expect(await screen.findByRole('link', { name: /Hayvanlar.*doğa, okul/ })).toBeTruthy()
  expect(screen.getByText('Sabitlenenler')).toBeTruthy()
})

test('yeni klasör açılır ve sohbet içine girer', async () => {
  await openMenu()
  await userEvent.selectOptions(screen.getByRole('combobox', { name: 'Klasör' }), 'Yeni klasör')
  await userEvent.type(screen.getByRole('textbox', { name: 'Klasörün adı' }), 'Okul')
  await userEvent.click(screen.getByRole('button', { name: 'Kaydet' }))
  const group = await screen.findByRole('group', { name: 'Okul' })
  expect(within(group).getByRole('link', { name: 'zürafa sorusu' })).toBeTruthy()
})

test('sohbet çöp kutusuna gider, geri alınır', async () => {
  await openMenu()
  await userEvent.click(screen.getByRole('button', { name: 'Çöp kutusuna taşı' }))
  await waitFor(() => expect(location.pathname).toBe('/'))
  await waitFor(() => expect(screen.queryByRole('link', { name: 'zürafa sorusu' })).toBeNull())
  await userEvent.click(screen.getByRole('link', { name: 'Çöp kutusu' }))
  await userEvent.click(await screen.findByRole('button', { name: 'Geri al' }))
  expect(await screen.findByRole('link', { name: 'zürafa sorusu' })).toBeTruthy()
})

test('kalıcı silme onay ister', async () => {
  server.trash = [server.chats.pop()!]
  history.replaceState(null, '', '/trash')
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'Kalıcı sil' }))
  expect(server.calls.some((c) => c.startsWith('DELETE'))).toBe(false)
  await userEvent.click(screen.getByRole('button', { name: 'Sohbeti sil' }))
  expect(await screen.findByText('Çöp kutusu boş.')).toBeTruthy()
})

test('soru düzenlenince yeni dal açılır', async () => {
  await openChat()
  await userEvent.click(screen.getByRole('button', { name: 'Soruyu düzenle' }))
  const box = screen.getByRole('textbox', { name: 'Sorunun yeni hali' })
  await userEvent.clear(box)
  await userEvent.type(box, 'deve sorusu')
  await userEvent.click(screen.getByRole('button', { name: 'Yeniden sor' }))
  expect(server.bodies).toContainEqual({ content: 'deve sorusu', model: 'qwen3-vl:8b-instruct', editOf: 'u' })
  expect(await screen.findByRole('heading', { name: 'deve sorusu' })).toBeTruthy()
  expect(FakeEventSource.all.some((e) => e.url.includes('/runs/'))).toBe(true)
})

test('dallar arasında gezilir', async () => {
  server.messages.x = [{ ...message('u', 'user', 'zürafa sorusu'), siblings: ['u0', 'u'] }, message('a', 'assistant', 'cevap')]
  await openChat()
  expect(screen.getByText('2 / 2')).toBeTruthy()
  expect((screen.getByRole('button', { name: 'Sonraki seçenek' }) as HTMLButtonElement).disabled).toBe(true)
  await userEvent.click(screen.getByRole('button', { name: 'Önceki seçenek' }))
  expect(server.bodies).toContainEqual({ messageId: 'u0' })
})

test('asistan yazılır ve yeni sohbette seçilir', async () => {
  history.replaceState(null, '', '/assistants')
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'Yeni asistan' }))
  await userEvent.type(screen.getByRole('textbox', { name: 'Asistanın adı' }), 'PHP öğretmeni')
  await userEvent.type(screen.getByRole('textbox', { name: 'Asistanın talimatı' }), 'PHP anlat')
  await userEvent.click(screen.getByRole('button', { name: 'Asistanı kaydet' }))
  expect(await screen.findByRole('heading', { name: 'PHP öğretmeni' })).toBeTruthy()
  await userEvent.click(screen.getByRole('link', { name: 'Yeni sohbet' }))
  await userEvent.selectOptions(await screen.findByRole('combobox', { name: 'Asistan' }), 'PHP öğretmeni')
  await userEvent.type(screen.getByRole('textbox', { name: 'Mesajın' }), 'selam{Enter}')
  await waitFor(() => expect(server.bodies).toContainEqual({ model: 'qwen3-vl:8b-instruct', assistantId: 'assistants1' }))
})

test('genel talimat kaydedilir', async () => {
  history.replaceState(null, '', '/assistants')
  render(<App />)
  await userEvent.type(await screen.findByRole('textbox', { name: 'Genel talimat' }), 'Kısa yaz')
  await userEvent.click(screen.getByRole('button', { name: 'Talimatı kaydet' }))
  await waitFor(() => expect(server.instructions).toBe('Kısa yaz'))
  expect(await screen.findByText('Kaydedildi')).toBeTruthy()
})

test('hazır istem mesaja eklenir', async () => {
  server.prompts = [{ id: 'p', title: 'Özetle', content: 'Şunu özetle: ' }]
  render(<App />)
  await userEvent.selectOptions(await screen.findByRole('combobox', { name: 'Hazır istem ekle' }), 'Özetle')
  await act(async () => undefined)
  expect((screen.getByRole('textbox', { name: 'Mesajın' }) as HTMLTextAreaElement).value).toBe('Şunu özetle: ')
})

test('klasörün adı değişir', async () => {
  server.folders = [{ id: 'f1', name: 'Okul' }]
  render(<App />)
  const group = await screen.findByRole('group', { name: 'Okul' })
  await userEvent.click(within(group).getByRole('button', { name: 'Okul klasörünü düzenle' }))
  const box = within(group).getByRole('textbox', { name: 'Klasörün adı' })
  await userEvent.clear(box)
  await userEvent.type(box, 'Üniversite{Enter}')
  expect(await screen.findByRole('group', { name: 'Üniversite' })).toBeTruthy()
})

test('klasör onayla silinir, sohbeti listede kalır', async () => {
  server.folders = [{ id: 'f1', name: 'Okul' }]
  server.chats[0]!.folderId = 'f1'
  render(<App />)
  const group = await screen.findByRole('group', { name: 'Okul' })
  await userEvent.click(within(group).getByRole('button', { name: 'Okul klasörünü düzenle' }))
  await userEvent.click(within(group).getByRole('button', { name: 'Klasörü sil' }))
  expect(server.folders).toHaveLength(1)
  await userEvent.click(within(group).getByRole('button', { name: 'Sil' }))
  await waitFor(() => expect(screen.queryByRole('group', { name: 'Okul' })).toBeNull())
  expect(screen.getByRole('link', { name: 'fil sorusu' })).toBeTruthy()
})
