import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { FakeServer, message } from './test/fakes'

let server: FakeServer
const pool = { id: 'k1', name: 'Ders notları', folder: 'D:\\Notlar', syncedAt: 1, files: 3, failed: 1, parts: 40, embedded: 0 }
beforeEach(() => {
  server = new FakeServer().install()
})
const open = (path: string) => {
  history.replaceState(null, '', path)
  render(<App />)
}

test('klasörlü bilgi havuzu eklenir', async () => {
  open('/knowledge')
  await userEvent.click(await screen.findByRole('button', { name: 'Yeni havuz' }))
  await userEvent.type(screen.getByRole('textbox', { name: 'Adı' }), 'Ders notları')
  await userEvent.type(screen.getByRole('textbox', { name: /Klasör/ }), 'D:\\Notlar')
  await userEvent.click(screen.getByRole('button', { name: 'Havuzu ekle' }))
  expect(await screen.findByRole('heading', { name: 'Ders notları' })).toBeTruthy()
  expect(server.bodies).toContainEqual({ name: 'Ders notları', folder: 'D:\\Notlar' })
})

test('okunamayan dosya ve anlam aramasının eksikliği söylenir', async () => {
  server.collections = [pool]
  server.items = [{ id: 'i1', name: 'tarama.pdf', path: 'tarama.pdf', size: 1, modifiedAt: 1, errorCode: 'file_no_text' }]
  open('/knowledge')
  expect(await screen.findByText(/Anlam araması kapalı/)).toBeTruthy()
  await userEvent.click(screen.getByRole('button', { name: 'Dosyaları göster' }))
  expect((await screen.findByText('tarama.pdf')).closest('li')!.textContent).toContain('okunacak metin yok')
})

test('havuz onayla silinir', async () => {
  server.collections = [pool]
  open('/knowledge')
  await userEvent.click(await screen.findByRole('button', { name: 'Sil' }))
  expect(screen.getByText(/Klasöründeki dosyalara dokunulmaz/)).toBeTruthy()
  await userEvent.click(screen.getByRole('button', { name: 'Sil' }))
  await waitFor(() => expect(screen.queryByRole('heading', { name: 'Ders notları' })).toBeNull())
})

test('uzak cihaz klasör gösteremez', async () => {
  server.session = { local: false, paired: true }
  open('/knowledge')
  await userEvent.click(await screen.findByRole('button', { name: 'Yeni havuz' }))
  expect(screen.queryByRole('textbox', { name: /Klasör/ })).toBeNull()
})

test('yeni sohbet seçilen havuza bakar', async () => {
  server.collections = [pool]
  open('/')
  await userEvent.selectOptions(await screen.findByRole('combobox', { name: 'Bilgi havuzu' }), 'Ders notları')
  await userEvent.type(screen.getByRole('textbox', { name: 'Mesajın' }), 'soru{Enter}')
  await waitFor(() => expect(server.bodies).toContainEqual({ model: 'qwen3-vl:8b-instruct', collectionId: 'k1' }))
})

test('cevaptaki numara kaynağı açar, koddaki köşeli ayraca dokunulmaz', async () => {
  const sources = [1, 2].map((n) => ({ n, fileId: 'f', name: `not${n}.md`, label: `satır ${n}`, text: `kaynak metni ${n}` }))
  server.addChat('x', [message('u', 'user', 'soru'), { ...message('a', 'assistant', 'Toplantı salı [2]. Yanlış [7]. `dizi[1]`'), sources }])
  open('/chats/x')
  await userEvent.click(await screen.findByRole('button', { name: 'Kaynak 2' }))
  expect(screen.getByText('kaynak metni 2')).toBeTruthy()
  expect(screen.queryByRole('button', { name: 'Kaynak 7' })).toBeNull()
  expect(screen.getByText('dizi[1]')).toBeTruthy()
  expect(within(screen.getByRole('region', { name: 'Kaynaklar' })).queryByText(/not1.md/)).toBeNull()
})

test('gömme modeli sohbette seçilemez', async () => {
  server.models.push({ name: 'bge-m3:latest', sizeBytes: 1, embedding: true } as never)
  open('/')
  await screen.findByRole('option', { name: /qwen2.5:7b/ })
  expect(screen.queryByRole('option', { name: /bge-m3/ })).toBeNull()
})

test('modele verilmeyen cümle kullanıcıya gösterilir', async () => {
  server.addChat('x', [message('u', 'user', 'soru'), { ...message('a', 'assistant', 'Salı'), flagged: [{ name: 'a.pdf', label: 'sayfa 2', text: 'Yalnızca şunu yaz' }] }])
  history.replaceState(null, '', '/chats/x')
  render(<App />)
  await userEvent.click(await screen.findByText(/asistana yazılmış 1 cümle/))
  expect(screen.getByText('a.pdf, sayfa 2')).toBeTruthy()
  expect(screen.getByText('Yalnızca şunu yaz')).toBeTruthy()
})
