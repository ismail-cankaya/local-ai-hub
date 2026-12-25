import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, expect, test } from 'vitest'
import { App } from './App'
import { FakeServer } from './test/fakes'

let server: FakeServer
beforeEach(() => {
  server = new FakeServer().install()
})
const open = (path: string) => {
  history.replaceState(null, '', path)
  render(<App />)
}

test('beceri yazılır ve yalnızca seçildiği soruyla gider', async () => {
  open('/assistants')
  await userEvent.click(await screen.findByRole('button', { name: 'Yeni beceri' }))
  await userEvent.type(screen.getByLabelText('Becerinin adı'), 'Rapor')
  await userEvent.type(screen.getByLabelText('Ne zaman kullanılır?'), 'Rapor istenince')
  await userEvent.type(screen.getByLabelText('Adımlar'), 'Tarihi yaz')
  await userEvent.click(screen.getByRole('button', { name: 'Beceriyi kaydet' }))
  await screen.findByRole('heading', { name: 'Rapor' })
  await userEvent.click(screen.getByRole('link', { name: 'Yeni sohbet' }))
  await userEvent.selectOptions(await screen.findByLabelText('Beceri seç'), 'Rapor')
  await userEvent.type(screen.getByLabelText('Mesajın'), 'hazırla{Enter}')
  await screen.findByRole('heading', { name: 'hazırla' })
  expect(server.bodies).toContainEqual(expect.objectContaining({ content: 'hazırla', skill: 'skills1' }))
})

test('remote-control eşleşmesi iki ekrandaki sayıyı karşılaştırtır', async () => {
  open('/connections')
  const card = within(await screen.findByRole('region', { name: 'remote-control' }))
  await userEvent.type(card.getByLabelText('Eşleştirme kodu'), '123456')
  await userEvent.click(card.getByRole('button', { name: 'Eşleştir' }))
  await card.findByText('042684')
  await userEvent.click(card.getByRole('button', { name: 'Sayılar aynı' }))
  await card.findByText(/Masaüstü ile eşleşti/)
  await userEvent.click(card.getByRole('button', { name: 'Eşleşmeyi kaldır' }))
  await card.findByLabelText('Eşleştirme kodu')
})
