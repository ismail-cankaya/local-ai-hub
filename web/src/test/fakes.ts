import { vi } from 'vitest'
import type { Chat, Message } from '../api'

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
  calls: string[] = []
  nextError: { status: number; code: string } | null = null
  private n = 0

  install() {
    vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
      const method = init?.method ?? 'GET'
      this.calls.push(`${method} ${url}`)
      const [status, body] = this.handle(method, url.replace('/api/v1', ''), init?.body ? JSON.parse(String(init.body)) : {})
      return new Response(JSON.stringify(body), { status })
    })
    return this
  }

  addChat(id: string, messages: Message[]) {
    this.chats.unshift({ id, title: messages[0]?.content ?? '', model: 'qwen2.5:7b', createdAt: 1, updatedAt: 1 })
    this.messages[id] = messages
  }

  private handle(method: string, path: string, body: { content?: string; model?: string }): [number, unknown] {
    if (path === '/health') return [200, { status: 'ok', version: 't', engine: this.engine }]
    if (path === '/models') {
      return this.engine.ok
        ? [200, { models: [{ name: 'qwen3-vl:8b-instruct', sizeBytes: 6e9 }, { name: 'qwen2.5:7b', sizeBytes: 4e9 }] }]
        : [503, { error: { code: this.engine.errorCode } }]
    }
    if (method === 'POST' && this.nextError) {
      const e = this.nextError
      this.nextError = null
      return [e.status, { error: { code: e.code } }]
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
