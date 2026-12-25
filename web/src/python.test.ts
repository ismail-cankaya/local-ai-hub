import { expect, test, vi } from 'vitest'
import { runJob, RUN_LIMIT } from './python'

const flush = () => vi.advanceTimersByTimeAsync(5)

function setup(claim = 200) {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
  const seen: { address: string; body?: unknown }[] = []
  vi.stubGlobal('fetch', async (address: string, init?: RequestInit) => {
    seen.push({ address, body: init?.body ? JSON.parse(init.body as string) : undefined })
    if (address.endsWith('/claim')) return Response.json(claim === 200 ? { job: { code: 'import pandas', files: [{ name: 'a.csv', data: btoa('x') }], packages: ['p.whl'] } } : { error: { code: 'job_taken' } }, { status: claim })
    if (address.endsWith('/result')) return Response.json({ ok: true })
    return new Response(new Uint8Array([1]))
  })
  const say = (data: unknown, source: unknown = document.querySelector('iframe')!.contentWindow) => dispatchEvent(new MessageEvent('message', { data, source: source as Window }))
  return { seen, say, result: () => seen.find((s) => s.address.endsWith('/result'))?.body }
}

test('iş alınır, kapalı çerçevede çalışır, sonuç gönderilir', async () => {
  const { seen, say, result } = setup()
  const done = runJob('i1')
  await flush()
  const frame = document.querySelector('iframe')!
  expect(frame.getAttribute('sandbox')).toBe('allow-scripts')
  const sent = vi.spyOn(frame.contentWindow!, 'postMessage').mockImplementation(() => {})
  say({ ready: true })
  expect(sent.mock.calls[0]![0]).toMatchObject({ code: 'import pandas', files: [{ name: 'a.csv' }], wheels: [{ name: 'p.whl' }] })
  say({ output: 'sahte' }, window) // başka pencereden gelen sonuç sayılmaz
  expect(result()).toBeUndefined()
  say({ started: true })
  say({ output: '3\n', files: [{ name: 'g.png', data: new Uint8Array([65]) }] })
  await done
  expect(result()).toEqual({ output: '3\n', files: [{ name: 'g.png', data: btoa('A') }] })
  expect(document.querySelector('iframe')).toBeNull()
  expect(seen.some((s) => s.address.endsWith('/sandbox/packages/p.whl'))).toBe(true)
  vi.useRealTimers()
})

test('bitmeyen kod kesilir', async () => {
  const { say, result } = setup()
  const done = runJob('i1')
  await flush()
  say({ started: true })
  await vi.advanceTimersByTimeAsync(RUN_LIMIT - 1000)
  say({ started: true }) // kod süresini uzatmaya çalışıyor
  await vi.advanceTimersByTimeAsync(1000)
  await done
  expect(result()).toMatchObject({ error: 'Kod 30 saniyede bitmedi, durduruldu' })
  expect(document.querySelector('iframe')).toBeNull()
  vi.useRealTimers()
})

test('işi başka ekran aldıysa hiçbir şey yapılmaz', async () => {
  const { seen } = setup(409)
  await runJob('i1')
  expect(seen).toHaveLength(1)
  vi.useRealTimers()
})
