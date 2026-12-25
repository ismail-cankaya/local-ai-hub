import { vi } from 'vitest'
import type { Chat, Download, Evals, Message, Resources } from '../api'

export class FakeEventSource extends EventTarget {
  static all: FakeEventSource[] = []
  static CLOSED = 2
  readyState = 1
  constructor(public url: string) {
    super()
    FakeEventSource.all.push(this)
  }
  emit(type: string, data: unknown) {
    this.dispatchEvent(new MessageEvent(type, { data: JSON.stringify(data) }))
  }
  close() {
    this.readyState = 2
  }
}

/** Servisin gerçek sözleşmesini bellekte uygular. */
export class FakeServer {
  engine = { name: 'ollama', ok: true, version: '0.40.25', errorCode: undefined as string | undefined }
  chats: Chat[] = []
  messages: Record<string, Message[]> = {}
  models = [{ name: 'qwen3-vl:8b-instruct', sizeBytes: 6 * 2 ** 30 }, { name: 'qwen2.5:7b', sizeBytes: 4 * 2 ** 30 }]
  downloads: Download[] = []
  resources: Resources = {
    gpus: [{ name: 'RTX 3070 Ti', total: 8 * 2 ** 30, used: 2 ** 30, powerLimit: 30 }],
    memory: { total: 32 * 2 ** 30, free: 8 * 2 ** 30 },
    disk: { path: 'C:\\m', free: 50 * 2 ** 30, total: 500 * 2 ** 30 },
    limits: { gpu: 5.3 * 2 ** 30, any: 19 * 2 ** 30 },
    onBattery: true,
    loaded: [],
  }
  job: Evals['job'] = null
  scores: Evals['scores'] = []
  bodies: unknown[] = []
  calls: string[] = []
  nextError: { status: number; code: string } | null = null
  private n = 0

  install() {
    vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
      const method = init?.method ?? 'GET'
      this.calls.push(`${method} ${url}`)
      if (init?.body) this.bodies.push(JSON.parse(String(init.body)))
      const [status, body] = this.handle(method, url.replace('/api/v1', ''), init?.body ? JSON.parse(String(init.body)) : {})
      return new Response(JSON.stringify(body), { status })
    })
    return this
  }

  addChat(id: string, messages: Message[]) {
    this.chats.unshift({ id, title: messages[0]?.content ?? '', model: 'qwen2.5:7b', createdAt: 1, updatedAt: 1 })
    this.messages[id] = messages
  }

  private handle(method: string, path: string, body: { content?: string; model?: string; name?: string }): [number, unknown] {
    if (path === '/health') return [200, { status: 'ok', version: 't', engine: this.engine }]
    if (path === '/system/resources') return [200, this.resources]
    if (path === '/system/release-gpu') {
      this.resources = { ...this.resources, loaded: [] }
      return [200, { ok: true }]
    }
    if (path === '/models/load') {
      this.resources = { ...this.resources, loaded: [{ name: body.model ?? '', size: 4, onGpu: 3 }] }
      return [200, { ok: true }]
    }
    if (path === '/evals/cancel' && this.job) this.job = { ...this.job, running: false, cancelled: true }
    if (path.startsWith('/evals')) return [200, { job: this.job, scores: this.scores }]
    if (path === '/downloads') return [200, { downloads: this.downloads }]
    if (path === '/models' && method === 'GET') {
      return this.engine.ok
        ? [200, { models: this.models }]
        : [503, { error: { code: this.engine.errorCode } }]
    }
    if (method === 'POST' && this.nextError) {
      const e = this.nextError
      this.nextError = null
      return [e.status, { error: { code: e.code } }]
    }
    if (path === '/models') {
      this.downloads = [{ name: body.name ?? '', status: 'running', total: 400, completed: 100 }]
      return [200, { downloads: this.downloads }]
    }
    if (path === '/downloads/cancel') {
      this.downloads = this.downloads.map((d) => ({ ...d, status: 'cancelled' }))
      return [200, { downloads: this.downloads }]
    }
    if (method === 'DELETE') {
      const name = new URLSearchParams(path.split('?')[1]).get('name')
      this.models = this.models.filter((m) => m.name !== name)
      return [200, { ok: true }]
    }
    if (path === '/chats' && method === 'GET') return [200, { chats: this.chats }]
    if (path === '/chats') {
      const id = `c${++this.n}`
      this.addChat(id, [])
      return [201, { chat: this.chats[0] }]
    }
    if (path.endsWith('/cancel')) return [200, { ok: true }]
    const [, , id = '', , target, regen] = path.split('/')
    const list = this.messages[id]
    if (!list) return [404, { error: { code: 'not_found' } }]
    if (method === 'GET') return [200, { chat: this.chats.find((c) => c.id === id), messages: list }]
    if (regen) this.messages[id] = list.filter((m) => m.id !== target)
    else list.push(message(`u${++this.n}`, 'user', body.content ?? ''))
    const runId = `r${++this.n}`
    this.messages[id]!.push({ ...message(`a${this.n}`, 'assistant', '', 'running'), runId, model: body.model })
    return [202, { runId }]
  }
}

export function message(id: string, role: 'user' | 'assistant', content: string, status: Message['status'] = 'complete'): Message {
  return { id, role, content, status, createdAt: 1 }
}
