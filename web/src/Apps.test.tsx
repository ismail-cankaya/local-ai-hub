import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { FakeServer } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
  server.collections.push({ id: 'k1', name: 'Ders', syncedAt: 0, files: 1, failed: 0, parts: 1, embedded: 0 })
})

test('anahtar bir kez gösterilir, kullanım görülür, iptal iki adımdır', async () => {
  history.replaceState(null, '', '/apps')
  render(<App />)
  await userEvent.click(await screen.findByRole('button', { name: 'Uygulama ekle' }))
  await userEvent.type(screen.getByLabelText('Ad'), 'DavetKart')
  await userEvent.click(await screen.findByLabelText('Ders'))
  await userEvent.click(screen.getByRole('button', { name: 'Kaydet' }))
  expect(server.bodies).toContainEqual({ name: 'DavetKart', dailyLimit: 0, models: [], pools: ['k1'] })
  await screen.findByText('hub-GİZLİ')
  await screen.findByText(/MCP'ye açık: Ders/)

  await userEvent.click(screen.getByRole('button', { name: 'İstekleri göster' }))
  await screen.findByText('12 jeton, 1,5 sn')

  // Sonraki işlemde anahtar ekrandan kalkar.
  await userEvent.click(screen.getByRole('button', { name: 'Düzenle' }))
  await userEvent.click(screen.getByRole('button', { name: 'Kaydet' }))
  expect(screen.queryByText('hub-GİZLİ')).toBeNull()

  await userEvent.click(screen.getByRole('button', { name: 'Anahtarı iptal et' }))
  await userEvent.click(screen.getByRole('button', { name: 'İptal et ve sil' }))
  await screen.findByText('Henüz bağlı uygulama yok.')
})
