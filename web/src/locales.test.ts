import enMobile from '../../mobile/assets/en_mobile.json'
import enPhone from '../../mobile/assets/en.json'
import trMobile from '../../mobile/assets/tr_mobile.json'
import trPhone from '../../mobile/assets/tr.json'
import { afterEach, expect, test, vi } from 'vitest'
import en from './locales/en.json'
import raw from './locales/tr.json?raw'
import tr from './locales/tr.json'

afterEach(() => {
  localStorage.clear()
  vi.resetModules()
})

test('dil dosyasında yinelenen anahtar yoktur', () => {
  const keys = [...raw.matchAll(/^\s*"([^"]+)":/gm)].map((m) => m[1])
  expect(keys.filter((k, i) => keys.indexOf(k) !== i)).toEqual([])
})

const holes = (text: string) => (text.match(/\{\w+\}/g) ?? []).sort().join()

test.each([['web', tr, en], ['telefon', trMobile, enMobile]] as [string, Record<string, string>, Record<string, string>][])('%s: iki dilin anahtarları ve yer tutucuları aynıdır', (_, a, b) => {
  expect(Object.keys(b).sort()).toEqual(Object.keys(a).sort())
  expect(Object.keys(a).filter((k) => holes(a[k]!) !== holes(b[k]!) || !b[k]!.trim())).toEqual([])
})

test('telefon web ile aynı metinleri kullanır', () => {
  expect(trPhone).toEqual(tr)
  expect(enPhone).toEqual(en)
})

test('seçilen dil metinleri, sayıları ve sayfanın dilini değiştirir', async () => {
  localStorage.setItem('hub-language', 'en')
  vi.resetModules()
  const { t, errorText, formatSize } = await import('./i18n')
  expect([t('nav.new'), errorText('yok'), formatSize(1.5 * 2 ** 30), document.documentElement.lang]).toEqual(['New chat', 'That did not work. Try again.', '1.5 GB', 'en'])
})
