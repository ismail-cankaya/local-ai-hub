import { render, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { FakeServer } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  history.replaceState(null, '', '/models')
})
const row = async (name: string) => (await screen.findByRole('heading', { name })).closest('li')!

test('kurulu modeller boyutuyla listelenir ve varsayılan seçilir', async () => {
  render(<App />)
  const li = await row('qwen2.5:7b')
  expect(li.textContent).toContain('4,0 GB')
  await userEvent.click(within(li).getByRole('button', { name: 'Varsayılan yap' }))
  expect(within(li).getByText('Varsayılan')).toBeTruthy()
  expect(localStorage.getItem('hub.model')).toBe('qwen2.5:7b')
})

test('silme önce sorar, onaydan sonra siler', async () => {
  render(<App />)
  const li = await row('qwen2.5:7b')
  await userEvent.click(within(li).getByRole('button', { name: 'Sil' }))
  expect(server.calls.some((c) => c.startsWith('DELETE'))).toBe(false)
  await userEvent.click(within(li).getByRole('button', { name: 'Modeli sil' }))
  expect(server.calls).toContain('DELETE /api/v1/models?name=qwen2.5%3A7b')
  await waitFor(() => expect(screen.queryByRole('heading', { name: 'qwen2.5:7b' })).toBeNull())
})

test('indirme ilerler, iptal edilir ve sürdürülebilir', async () => {
  render(<App />)
  await userEvent.type(await screen.findByRole('textbox', { name: 'Model adı' }), 'bge-m3')
  await userEvent.click(screen.getByRole('button', { name: 'İndir' }))
  const bar = await screen.findByRole('progressbar')
  expect(bar.getAttribute('value')).toBe('0.25')
  await userEvent.click(screen.getByRole('button', { name: 'İndirmeyi durdur' }))
  expect(await screen.findByText(/İndirme durdu/)).toBeTruthy()
  await userEvent.click(screen.getByRole('button', { name: 'Sürdür' }))
  expect(await screen.findByRole('progressbar')).toBeTruthy()
})

test('geçersiz ad açıklanır', async () => {
  render(<App />)
  server.nextError = { status: 400, code: 'bad_model_name' }
  await userEvent.type(await screen.findByRole('textbox', { name: 'Model adı' }), 'hf.co/a')
  await userEvent.click(screen.getByRole('button', { name: 'İndir' }))
  expect((await screen.findByRole('alert')).textContent).toContain('Ollama kitaplığındaki')
})

test('modelin bu bilgisayara uygunluğu ve pil uyarısı görünür', async () => {
  server.models.push({ name: 'dev:70b', sizeBytes: 40 * 2 ** 30 })
  render(<App />)
  await waitFor(async () => expect((await row('qwen2.5:7b')).textContent).toContain('Ekran kartına sığar'))
  expect((await row('qwen3-vl:8b-instruct')).textContent).toContain('Bir kısmı işlemcide çalışır')
  expect((await row('dev:70b')).textContent).toContain('Bu bilgisayara büyük')
  expect(screen.getByText(/Bilgisayar pilde/)).toBeTruthy()
  expect(screen.getByText(/50,0 GB boş/)).toBeTruthy()
})

test('bellekteki model görünür, ekran kartı boşaltılır', async () => {
  server.resources.loaded = [{ name: 'qwen2.5:7b', size: 4, onGpu: 4 }]
  render(<App />)
  await waitFor(async () => expect((await row('qwen2.5:7b')).textContent).toContain('Bellekte, tamamı ekran kartında'))
  await userEvent.click(screen.getByRole('button', { name: 'Ekran kartını boşalt' }))
  expect(server.calls).toContain('POST /api/v1/system/release-gpu')
  await waitFor(() => expect(screen.queryByRole('button', { name: 'Ekran kartını boşalt' })).toBeNull())
})

test('model önceden belleğe alınır', async () => {
  render(<App />)
  await userEvent.click(within(await row('qwen2.5:7b')).getByRole('button', { name: 'Belleğe al' }))
  await waitFor(async () => expect((await row('qwen2.5:7b')).textContent).toContain('Bellekte'))
})

test('önerilen model adı yazılmadan indirilir, kurulu olan önerilmez', async () => {
  server.models.push({ name: 'lfm2.5:8b', sizeBytes: 5 * 2 ** 30 })
  render(<App />)
  await row('lfm2.5:8b')
  const li = await row('qwen3.5:4b')
  await waitFor(() => expect(li.textContent).toContain('Ekran kartına sığar'))
  expect(li.textContent).toContain('3,1 GB')
  expect(screen.queryByRole('button', { name: 'lfm2.5:8b indir' })).toBeNull()
  await userEvent.click(within(li).getByRole('button', { name: 'qwen3.5:4b indir' }))
  expect(server.bodies).toContainEqual({ name: 'qwen3.5:4b' })
  expect(await screen.findByRole('progressbar', { name: 'qwen3.5:4b' })).toBeTruthy()
  expect(screen.queryByRole('button', { name: 'qwen3.5:4b indir' })).toBeNull()
  expect((screen.getByRole('button', { name: 'gemma4:e4b indir' }) as HTMLButtonElement).disabled).toBe(true)
})

test('bağlam uzunluğu modele göre değişir ve sığıp sığmadığı söylenir', async () => {
  render(<App />)
  const li = within(await row('qwen2.5:7b'))
  await li.findByText('Ekran kartına sığar, hızlı çalışır')
  await userEvent.click(li.getByText('Bağlam uzunluğu'))
  const select = await li.findByLabelText(/^Bir seferde okuyabildiği/)
  within(select).getByRole('option', { name: '8.192 jeton, yaklaşık 14 sayfa (varsayılan)' })
  await userEvent.selectOptions(select, '32768')
  expect(server.bodies).toContainEqual({ model: 'qwen2.5:7b', tokens: 32768 })
  await li.findByText(/^Bir kısmı işlemcide çalışır/)
})
