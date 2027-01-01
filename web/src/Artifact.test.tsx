import { act, render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test, vi } from 'vitest'
import { App } from './App'
import { parseCsv } from './Artifact'
import { FakeServer, message } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  history.replaceState(null, '', '/chats/x')
})
const openPanel = async (answer: string, button = 'Panelde aç') => {
  server.addChat('x', [message('u', 'user', 'yaz'), message('a', 'assistant', answer)])
  render(<App />)
  await userEvent.click((await screen.findAllByRole('button', { name: button }))[0]!)
  return screen.findByRole('complementary')
}

test('seçili bölüm karakter sırasıyla gönderilir, gelen sürüm gösterilir', async () => {
  const panel = await openPanel('# Rapor 😀\n\nBirinci.\n\nİkinci.')
  expect(within(panel).getByRole('heading', { name: 'Rapor 😀' })).toBeTruthy()
  const box = within(panel).getByRole('textbox', { name: 'Metin' }) as HTMLTextAreaElement
  const from = box.value.indexOf('Birinci.')
  box.setSelectionRange(from, from + 8)
  act(() => void box.dispatchEvent(new Event('selectionchange')))
  expect(within(panel).getByText('Seçili 8 karakter değişecek.')).toBeTruthy()
  await userEvent.type(within(panel).getByRole('textbox', { name: 'Ne değişsin?' }), 'kısalt{Enter}')
  // 😀 iki JavaScript birimi, tek karakterdir.
  await waitFor(() => expect(server.bodies).toContainEqual({ base: 1, from: from - 1, to: from + 7, request: 'kısalt', model: 'qwen3-vl:8b-instruct' }))
  expect(await within(panel).findByText('Model bölümü yazıyor.')).toBeTruthy()
  act(() => server.finishEdit('# Rapor 😀\n\nBir.\n\nİkinci.', 'kısalt'))
  await waitFor(() => expect(box.value).toContain('Bir.'))
})

test('elle düzenleme sürüm açar, eski sürüme dönülür', async () => {
  const panel = await openPanel('bir')
  const box = within(panel).getByRole('textbox', { name: 'Metin' }) as HTMLTextAreaElement
  await userEvent.type(box, ' iki')
  await userEvent.click(within(panel).getByRole('button', { name: 'Kaydet' }))
  await waitFor(() => expect(server.versions).toHaveLength(2))
  await userEvent.selectOptions(within(panel).getByRole('combobox', { name: 'Sürüm' }), '1')
  await waitFor(() => expect(box.value).toBe('bir'))
  await userEvent.click(within(panel).getByRole('button', { name: 'Bu sürüme dön' }))
  await waitFor(() => expect(server.versions.map((v) => v.content)).toEqual(['bir', 'bir iki', 'bir']))
})

test('kod bloğu panelde açılır, sayfa kapalı çerçevede çalışır', async () => {
  const panel = await openPanel('Buyur:\n\n```html\n<title>Hesap</title><b>x</b>\n```')
  expect(server.versions[0]!.content).toBe('<title>Hesap</title><b>x</b>')
  await userEvent.click(within(panel).getByRole('button', { name: 'Önizle' }))
  const frame = (await within(panel).findByTitle('Önizleme')) as HTMLIFrameElement
  expect(frame.getAttribute('sandbox')).toBe('allow-scripts')
  expect(frame.getAttribute('src')).toBe('/api/v1/artifacts/a1/preview?v=1')
})

test('CSV tırnak ve satır sonuyla okunur', () => {
  expect(parseCsv('ad;not\r\n"Ali; Can";"a ""b""\nc"\n')).toEqual([['ad', 'not'], ['Ali; Can', 'a "b"\nc']])
  expect(parseCsv('a,b\n1,2')).toEqual([['a', 'b'], ['1', '2']])
})

test('metin kaydedilip Word olarak iner, hata sayfada görünür', async () => {
  const saved: string[] = []
  vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: () => 'blob:x', revokeObjectURL: () => undefined }))
  const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) { saved.push(this.download) })
  const panel = await openPanel('# Rapor')
  await userEvent.type(within(panel).getByRole('textbox', { name: 'Metin' }), ' sonu')
  const formats = within(panel).getByRole('combobox', { name: 'Belge olarak indir' })
  await userEvent.selectOptions(formats, 'docx')
  await waitFor(() => expect(saved).toHaveLength(1))
  expect(server.versions.map((v) => v.content)).toEqual(['# Rapor', '# Rapor sonu'])
  expect(server.calls.some((c) => c.includes('/artifacts/a1/export?format=docx&v=2'))).toBe(true)
  server.printing = false
  await userEvent.selectOptions(formats, 'pdf')
  expect((await within(panel).findByRole('alert')).textContent).toContain('PDF hazırlanamadı')
  click.mockRestore()
})

test('galeriden görsel ve konuşmacı notu imlecin yerine eklenir, önizlemede görsel görünür', async () => {
  server.pictures = [{ id: 'p1', status: 'complete', kind: 'create', prompt: 'mavi [kuş]', model: 'm', width: 4, height: 3, seed: 1, imageId: 'IMG1', createdAt: 1 }]
  const panel = await openPanel('Bir\n\nİki')
  const box = within(panel).getByRole('textbox', { name: 'Metin' }) as HTMLTextAreaElement
  box.setSelectionRange(3, 3)
  await userEvent.click(within(panel).getByRole('button', { name: 'Görsel ekle' }))
  await userEvent.click(await within(panel).findByRole('button', { name: 'mavi [kuş]' }))
  expect(box.value).toBe('Bir\n\n![mavi kuş](/api/v1/images/IMG1)\n\nİki')
  box.setSelectionRange(box.value.length, box.value.length)
  await userEvent.click(within(panel).getByRole('button', { name: 'Konuşmacı notu ekle' }))
  expect(box.value.endsWith('İki\n\n> Konuşmacı notu: ')).toBe(true)
  await userEvent.click(within(panel).getByRole('button', { name: 'Önizle' }))
  expect((await within(panel).findByRole('img', { name: 'mavi kuş' })).getAttribute('src')).toBe('/api/v1/images/IMG1')
})
