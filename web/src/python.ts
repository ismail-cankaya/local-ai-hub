import { api, type PythonJob, type PythonOutcome } from './api'

const core = ['pyodide.mjs', 'pyodide.asm.mjs', 'pyodide.asm.wasm', 'python_stdlib.zip', 'pyodide-lock.json']
const LOAD_LIMIT = 60_000
export const RUN_LIMIT = 30_000

interface Part {
  name: string
  data: ArrayBuffer
}

async function part(name: string, address: string): Promise<Part> {
  const r = await fetch(address)
  if (!r.ok) throw new Error(`${name} okunamadı (${r.status})`)
  return { name, data: await r.arrayBuffer() }
}

/** Duyurulan Python işini alır, çalıştırır ve sonucunu gönderir. İşi başka ekran aldıysa sessizce çıkar. */
export async function runJob(id: string): Promise<void> {
  let job: PythonJob
  try {
    job = await api.claimJob(id)
  } catch {
    return
  }
  const outcome = await run(job).catch((e: unknown): PythonOutcome => ({ output: '', error: String(e) }))
  await api.finishJob(id, outcome).catch(() => undefined)
}

async function run(job: PythonJob): Promise<PythonOutcome> {
  const [parts, wheels] = await Promise.all([
    Promise.all(core.map((name) => part(name, `/vendor/pyodide/${name}`))),
    // Paketler yalnızca kod onlara benziyorsa yüklenir; açılışı birkaç saniye uzatırlar.
    Promise.all((/pandas|numpy|matplotlib|openpyxl|PIL/.test(job.code) ? job.packages : []).map((name) => part(name, `/api/v1/sandbox/packages/${name}`))),
  ])
  return inFrame({ core: parts, wheels, files: job.files.map((f) => ({ name: f.name, data: fromBase64(f.data) })), code: job.code })
}

type Reply = { ready: true } | { started: true } | { output: string; error?: string; files?: { name: string; data: Uint8Array }[] }

/** Kapalı çerçeveyi açar; süre dolunca çerçeveyi kaldırarak içindeki kodu keser. */
function inFrame(input: { core: Part[]; wheels: Part[]; files: Part[]; code: string }): Promise<PythonOutcome> {
  return new Promise((resolve) => {
    const frame = document.createElement('iframe')
    frame.setAttribute('sandbox', 'allow-scripts')
    frame.hidden = true
    frame.src = '/api/v1/sandbox/frame'
    const finish = (outcome: PythonOutcome) => {
      clearTimeout(timer)
      removeEventListener('message', onMessage)
      frame.remove()
      resolve(outcome)
    }
    // Kod da ileti gönderebilir; aynı aşama ikinci kez sayılmaz.
    let sent = false
    let started = false
    let timer = setTimeout(() => finish({ output: '', error: 'Python ortamı açılamadı' }), LOAD_LIMIT)
    const onMessage = (e: MessageEvent<Reply>) => {
      if (e.source !== frame.contentWindow) return
      if ('ready' in e.data) {
        if (sent) return
        sent = true
        frame.contentWindow!.postMessage(input, '*', [...input.core, ...input.wheels, ...input.files].map((p) => p.data))
      } else if ('started' in e.data) {
        if (started) return
        started = true
        clearTimeout(timer)
        timer = setTimeout(() => finish({ output: '', error: `Kod ${RUN_LIMIT / 1000} saniyede bitmedi, durduruldu` }), RUN_LIMIT)
      } else {
        finish({ output: e.data.output, error: e.data.error, files: e.data.files?.map((f) => ({ name: f.name, data: toBase64(f.data) })) })
      }
    }
    addEventListener('message', onMessage)
    document.body.append(frame)
  })
}

function fromBase64(text: string): ArrayBuffer {
  return Uint8Array.from(atob(text), (c) => c.charCodeAt(0)).buffer
}

function toBase64(data: Uint8Array): string {
  let out = ''
  for (let i = 0; i < data.length; i += 0x8000) out += String.fromCharCode(...data.subarray(i, i + 0x8000))
  return btoa(out)
}
