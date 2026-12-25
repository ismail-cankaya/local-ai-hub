import raw from './locales/tr.json?raw'
import { expect, test } from 'vitest'

test('dil dosyasında yinelenen anahtar yoktur', () => {
  const keys = [...raw.matchAll(/^\s*"([^"]+)":/gm)].map((m) => m[1])
  expect(keys.filter((k, i) => keys.indexOf(k) !== i)).toEqual([])
})
