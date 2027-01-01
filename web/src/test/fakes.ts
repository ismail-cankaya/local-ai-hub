import { vi } from 'vitest'
import type { BridgeState, Skill, App as LocalApp, Artifact, Assistant, Collection, FileInfo, Item, Memory, Project, Folder, Prompt, Backup, Chat, Device, Person, Share, Download, Evals, Message, Remote, Resources, Session, Speech, Voice, Helpers, WebSearch, Picture, Model, Job, Schedule, WorkspaceEnv, WorkspaceState, Connection, ToolCall, ToolInfo, Update, Study, StudyItem } from '../api'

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
  models: Model[] = [{ name: 'qwen3-vl:8b-instruct', sizeBytes: 6 * 2 ** 30, tools: true }, { name: 'qwen2.5:7b', sizeBytes: 4 * 2 ** 30, tools: true }]
  downloads: Download[] = []
  resources: Resources = {
    gpus: [{ name: 'RTX 3070 Ti', total: 8 * 2 ** 30, used: 2 ** 30, powerLimit: 30 }],
    memory: { total: 32 * 2 ** 30, free: 8 * 2 ** 30 },
    disk: { path: 'C:\\m', free: 50 * 2 ** 30, total: 500 * 2 ** 30 },
    limits: { gpu: 5.3 * 2 ** 30, any: 19 * 2 ** 30 },
    onBattery: true,
    loaded: [],
  }
  session: Session = { local: true, paired: true }
  devices: Device[] = []
  people: Person[] = [{ id: 'local', name: 'Yerel kullanıcı', role: 'owner', models: [], dailyLimit: 0, expiresAt: 0, usedToday: 0 }]
  shares: Share[] = []
  trash: Chat[] = []
  folders: Folder[] = []
  files: FileInfo[] = []
  collections: Collection[] = []
  apps: LocalApp[] = []
  projects: Project[] = []
  memories: Memory[] = []
  artifact: Artifact | null = null
  versions: { n: number; note: string; createdAt: number; content: string }[] = []
  editing = false
  search: WebSearch = { provider: '', hasKey: false, ready: false }
  speech: Speech = { ready: false, model: 'whisper-turbo', sentences: [{ text: 'Birinci cümle.', recorded: false }], results: [] }
  heard = ''
  voice: Voice = { voice: '', speed: 1, ready: false }
  sentences: string[] = []
  pictures: Picture[] = []
  pictureModels: string[] = []
  helpers: Helpers['items'] = [{ id: 'whisper', kind: 'speech-program', sizeBytes: 9 * 2 ** 20, installed: false }, { id: 'whisper-turbo', kind: 'speech-model', sizeBytes: 547 * 2 ** 20, installed: false }]
  helperDownloads: Download[] = []
  items: Item[] = []
  assistants: Assistant[] = []
  prompts: Prompt[] = []
  skills: Skill[] = []
  bridge: BridgeState = { paired: false }
  instructions = ''
  study: { study: Study; items: StudyItem[] } | null = null
  printing = true
  update: Update = { version: '6.3.0', enabled: true, checked: false, phase: '', done: 0, total: 0 }
  backups: Backup[] = []
  remote: Remote = { host: '', port: '7410', tailscale: { installed: true, running: true, host: 'pc.tail1.ts.net', https: true, serving: true, funnel: false } }
  job: Evals['job'] = null
  scores: Evals['scores'] = []
  toolScores: Evals['scores'] = []
  tools: ToolInfo[] = [{ name: 'calculate', level: 'read', enabled: true }, { name: 'web_search', level: 'network', enabled: true }]
  toolCalls: ToolCall[] = []
  connections: Connection[] = []
  task: Job | null = null
  schedules: Schedule[] = []
  workspace: WorkspaceState | null = null
  env: WorkspaceEnv = { status: 'missing', languages: [] }
  moved = false
  contextTokens = 8192
  bodies: unknown[] = []
  calls: string[] = []
  nextError: { status: number; code: string } | null = null
  private n = 0
  private images = 0

  finishEdit(content: string, note: string) {
    this.editing = false
    const n = this.versions.length + 1
    this.versions.push({ n, note, createdAt: n, content })
    this.artifact = { ...this.artifact!, version: n, content }
  }

  install() {
    vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
      const method = init?.method ?? 'GET'
      this.calls.push(`${method} ${url}`)
      const body = init?.body && !(init.body instanceof Blob) ? JSON.parse(String(init.body)) : {}
      if (init?.body) this.bodies.push(body)
      const n = /\/speech\?n=(\d+)$/.exec(url)?.[1]
      if (n) return this.sentences[Number(n)] ? new Response(this.sentences[Number(n)]) : new Response(null, { status: 204 })
      const [status, reply] = this.handle(method, url.replace('/api/v1', ''), body)
      return new Response(JSON.stringify(reply), { status })
    })
    return this
  }

  addChat(id: string, messages: Message[]) {
    this.chats.unshift({ id, title: messages[0]?.content ?? '', model: 'qwen2.5:7b', createdAt: 1, updatedAt: 1, pinned: false, tags: [] })
    this.messages[id] = messages
  }

  private handle(method: string, path: string, body: { content?: string; model?: string; text?: string; title?: string; instructions?: string; editOf?: string; messageId?: string; name?: string; host?: string; id?: string }): [number, unknown] {
    if (path === '/health') return [200, { status: 'ok', version: 't', engine: this.engine }]
    if (path === '/session') return [200, this.session]
    if (path.startsWith('/search')) {
      const q = decodeURIComponent(path.split('q=')[1] ?? '')
      return [200, { hits: this.chats.filter((c) => c.title.includes(q)).map((chat) => ({ chat, excerpt: `…${q} geçen yer` })) }]
    }
    const trashed = /^\/trash\/(\w+)/.exec(path)?.[1]
    if (path === '/trash') return [200, { chats: this.trash }]
    if (trashed) {
      const chat = this.trash.find((c) => c.id === trashed)!
      this.trash = this.trash.filter((c) => c !== chat)
      if (method === 'POST') this.chats.unshift(chat)
      return [200, { ok: true }]
    }
    if (path === '/folders' && method === 'POST') {
      this.folders.push({ id: 'f1', name: body.name ?? '' })
      return [200, { folder: this.folders.at(-1) }]
    }
    if (path === '/folders') return [200, { folders: this.folders }]
    if (path.startsWith('/folders/') && method === 'PATCH') {
      this.folders = this.folders.map((f) => (path.endsWith(f.id) ? { ...f, name: body.name ?? '' } : f))
      return [200, { ok: true }]
    }
    if (path.startsWith('/folders/')) {
      this.folders = []
      return [200, { ok: true }]
    }
    if (path === '/instructions') {
      if (method === 'POST') this.instructions = body.text ?? ''
      return [200, { text: this.instructions }]
    }
    for (const kind of ['assistants', 'prompts', 'skills'] as const) {
      if (path === `/${kind}` && method === 'POST') (this[kind] as unknown[]) = [...this[kind].filter((x) => x.id !== body.id), { ...body, id: body.id ?? `${kind}1` }]
      if (path.startsWith(`/${kind}/`)) (this[kind] as unknown[]) = this[kind].filter((x) => !path.endsWith(x.id))
      if (path.startsWith(`/${kind}`)) return [200, { [kind]: this[kind] }]
    }
    const own = /^\/chats\/(\w+)$/.exec(path)?.[1]
    if (own && method === 'PATCH') {
      this.chats = this.chats.map((c) => (c.id === own ? { ...c, ...body } : c))
      return [200, { ok: true }]
    }
    if (own && method === 'DELETE') {
      this.trash = this.chats.filter((c) => c.id === own)
      this.chats = this.chats.filter((c) => c.id !== own)
      return [200, { ok: true }]
    }
    if (path === '/update') return [200, this.update]
    if (path === '/backups') {
      if (method === 'POST') this.backups = [{ name: 'elle-1.db', kind: 'elle', sizeBytes: 5 * 2 ** 20, createdAt: 1 }, ...this.backups]
      return [200, { folder: 'C:\\veri\\backups', backups: this.backups }]
    }
    if (path === '/devices') return [200, { devices: this.devices }]
    if (path === '/devices/revoke') {
      this.devices = this.devices.filter((d) => d.id !== body.id)
      return [200, { devices: this.devices }]
    }
    if (path === '/remote') {
      if (method === 'POST') this.remote = { ...this.remote, host: body.host ?? '' }
      return [200, this.remote]
    }
    if (path === '/users') {
      if (method === 'POST') this.people = [...this.people.filter((p) => p.id !== body.id), { ...(body as unknown as Person), id: body.id ?? 'u9', expiresAt: 0, usedToday: 0 }]
      return [200, { users: this.people }]
    }
    if (path.startsWith('/users/')) {
      if (method === 'DELETE') this.people = this.people.filter((p) => !path.endsWith(p.id))
      return [200, { users: this.people }]
    }
    if (path === '/apps' && method === 'POST') {
      this.apps = [...this.apps.filter((a) => a.id !== body.id), { ...(body as unknown as LocalApp), id: body.id ?? 'a1', createdAt: 0, lastUsedAt: 0, today: 0, failed: 0, tokens: 0 }]
      return [200, { apps: this.apps, port: 7410, ...(!body.id && { token: 'hub-GİZLİ' }) }]
    }
    if (path.endsWith('/calls')) return [200, { calls: [{ kind: 'chat', model: 'm', promptTokens: 10, outputTokens: 2, durationMs: 1500, createdAt: 0 }] }]
    if (path.startsWith('/apps')) {
      if (method === 'DELETE') this.apps = this.apps.filter((a) => !path.endsWith(a.id))
      return [200, { apps: this.apps, port: 7410 }]
    }
    if (path === '/shares') return [200, { shares: this.shares }]
    if (path.startsWith('/shares/')) return (this.shares = []), [200, { ok: true }]
    if (path.endsWith('/share')) {
      this.shares = [{ id: 's1', chatId: path.split('/')[2]!, title: 'x', createdAt: Date.now(), expiresAt: Date.now() + 86_400_000 }]
      return [200, { path: '/shared/ABC', url: 'https://pc.tail1.ts.net/shared/ABC' }]
    }
    if (path === '/shared/ABC') return this.shares.length ? [200, { title: 'Gezi', createdAt: Date.now(), expiresAt: Date.now(), messages: [{ role: 'user', content: 'soru?' }, { role: 'assistant', content: '**cevap**' }] }] : [404, { error: { code: 'not_found' } }]
    if (path === '/pairing') return [200, { code: '123456', expiresAt: Date.now() + 300_000, url: 'https://pc.tail1.ts.net/pair#123456', qr: { size: 1, path: 'M0 0h1v1h-1z' } }]
    if (path === '/system/resources') return [200, this.resources]
    if (path === '/system/release-gpu') {
      this.resources = { ...this.resources, loaded: [] }
      return [200, { ok: true }]
    }
    if (path.startsWith('/models/context')) {
      if (method === 'POST') this.contextTokens = (body as unknown as { tokens: number }).tokens
      return [200, { tokens: this.contextTokens, usual: 8192, choices: [{ tokens: 8192, extra: 0 }, { tokens: 32768, extra: 2 * 2 ** 30 }] }]
    }
    if (path === '/models/load') {
      this.resources = { ...this.resources, loaded: [{ name: body.model ?? '', size: 4, onGpu: 3 }] }
      return [200, { ok: true }]
    }
    if (path === '/evals/cancel' && this.job) this.job = { ...this.job, running: false, cancelled: true }
    if (path.startsWith('/evals')) return [200, { job: this.job, scores: this.scores, toolScores: this.toolScores }]
    if (path === '/tools' && method === 'POST') this.tools = this.tools.map((x) => (x.name === body.name ? { ...x, enabled: (body as unknown as ToolInfo).enabled } : x))
    if (path === '/tools') return [200, { tools: this.tools, scores: this.toolScores }]
    if (path === '/tool-calls') return [200, { calls: this.toolCalls, more: false }]
    if (path === '/bridge/pair') return [200, { check: '042684' }]
    if (path === '/bridge/confirm') this.bridge = { paired: true, device: 'Masaüstü' }
    if (path === '/bridge' && method === 'DELETE') this.bridge = { paired: false }
    if (path.startsWith('/bridge')) return [200, this.bridge]
    if (path.startsWith('/connections')) {
      const [, , cid, action] = path.split('/')
      const b = body as unknown as Connection & { fingerprint?: string }
      if (method === 'POST' && !cid) this.connections.push({ id: `b${this.connections.length}`, name: b.name, command: b.command, args: b.args, url: b.url, enabled: true, tools: [{ name: 'oku', level: 'network', description: 'okur', parameters: {}, fingerprint: 'f1', enabled: false, changed: false }] })
      this.connections = this.connections.filter((c) => method !== 'DELETE' || c.id !== cid).map((c) => c.id !== cid ? c : action === 'enabled' ? { ...c, enabled: b.enabled } : action === 'tools' ? { ...c, tools: c.tools.map((x) => x.name === b.name ? { ...x, enabled: x.fingerprint === b.fingerprint, changed: false } : x) } : c)
      return [200, { connections: this.connections }]
    }
    if (path.includes('/calls/')) return [200, { ok: true }]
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
    if (path === '/update/check') return [200, (this.update = { ...this.update, checked: true, latest: '6.4.0' })]
    if (path === '/update/install') return [200, (this.update = { ...this.update, phase: 'downloading', done: 5 * 2 ** 20, total: 20 * 2 ** 20 })]
    if (path === '/backups/restore') return [200, { ok: true }]
    if (path === '/models') {
      this.downloads = [{ name: body.name ?? '', status: 'running', total: 400, completed: 100 }]
      return [200, { downloads: this.downloads }]
    }
    if (path === '/downloads/cancel') {
      this.downloads = this.downloads.map((d) => ({ ...d, status: 'cancelled' }))
      return [200, { downloads: this.downloads }]
    }
    if (method === 'DELETE' && path.startsWith('/models')) {
      const name = new URLSearchParams(path.split('?')[1]).get('name')
      this.models = this.models.filter((m) => m.name !== name)
      return [200, { ok: true }]
    }
    if (path === '/pairing/claim') {
      this.session = { local: false, paired: true }
      return [200, { ok: true }]
    }
    if (path.endsWith('/artifacts') && path.startsWith('/chats/')) return [200, { artifacts: this.artifact ? [this.artifact] : [] }]
    if (path.startsWith('/artifacts')) {
      const b = body as { title?: string; language?: string; content?: string; note?: string }
      if (path === '/artifacts') {
        this.versions = [{ n: 1, note: '', createdAt: 1, content: b.content! }]
        this.artifact = { id: 'a1', chatId: 'x', title: b.title!, language: b.language!, version: 1, content: b.content! }
      } else if (path.endsWith('/versions')) this.finishEdit(b.content!, b.note ?? '')
      else if (path.includes('/export')) return this.printing ? [200, {}] : [503, { error: { code: 'print_failed' } }]
      else if (path.endsWith('/edit')) this.editing = true
      else if (/versions\/\d+$/.test(path)) return [200, { version: this.versions[Number(path.split('/').at(-1)) - 1] }]
      return [200, { artifact: this.artifact, versions: this.versions.toReversed(), edit: { running: this.editing } }]
    }
    if (path === '/pictures' && method === 'POST') this.pictures.unshift({ ...(body as unknown as Picture), id: `p${this.pictures.length}`, status: 'queued', createdAt: Date.now() + this.pictures.length })
    if (path.startsWith('/pictures')) {
      const [, , id, action] = path.split('/')
      if (method === 'DELETE') this.pictures = this.pictures.filter((p) => p.id !== id)
      if (action === 'cancel') this.pictures = this.pictures.map((p) => (p.id === id ? { ...p, status: 'cancelled' } : p))
      return [200, { models: this.pictureModels, canEdit: this.pictureModels.includes('flux2-klein'), canUpscale: this.pictureModels.length > 0, pictures: this.pictures, more: false }]
    }
    if (path === '/voice' && method === 'POST') this.voice = { ...this.voice, ...(body as object) }
    if (path === '/voice') return [200, this.voice]
    if (path === '/speech/transcribe') return [200, { text: this.heard }]
    if (path === '/speech/test') this.speech = { ...this.speech, results: [{ model: body.model as 'whisper-turbo', errorRate: 0.125, seconds: 1, audioSeconds: 4, heard: [{ sentence: 0, text: 'Birinci' }], at: '' }] }
    if (path.startsWith('/speech/test/')) this.speech = { ...this.speech, sentences: this.speech.sentences.map((s) => ({ ...s, recorded: true })) }
    if (path === '/speech' && method === 'POST') this.speech = { ...this.speech, model: body.model! }
    if (path.startsWith('/speech')) return [200, this.speech]
    if (path === '/helpers' && method === 'POST') this.helperDownloads = [{ name: body.name!, status: 'running', total: 400, completed: 100 }]
    if (path === '/helpers/cancel') this.helperDownloads = this.helperDownloads.map((d) => ({ ...d, status: 'cancelled' }))
    if (path.startsWith('/helpers/') && method === 'DELETE') this.helpers = this.helpers.map((h) => (path.endsWith(`/${h.id}`) ? { ...h, installed: false } : h))
    if (path.startsWith('/helpers')) return [200, { items: this.helpers, downloads: this.helperDownloads }]
    if (path === '/web-search') {
      const b = body as { provider?: string; key?: string }
      if (method === 'POST') this.search = { provider: b.provider ?? '', hasKey: Boolean(b.key), ready: b.provider !== '' }
      return [200, this.search]
    }
    if (path === '/memories' && method === 'POST') this.memories = [{ id: body.id ?? 'm9', text: body.text ?? '', suggested: false, createdAt: 1 }, ...this.memories.filter((m) => m.id !== body.id)]
    if (path.startsWith('/memories/') && method === 'DELETE') this.memories = this.memories.filter((m) => !path.endsWith(m.id))
    if (path.startsWith('/memories')) return [200, { memories: this.memories, suggest: true }]
    if (path === '/projects' && method === 'POST') {
      const p = { id: 'p9', collectionId: 'k9', name: '', instructions: '', model: '', ...body } as Project
      this.projects = [...this.projects.filter((x) => x.id !== p.id), p]
      return [200, { project: p }]
    }
    if (path === '/projects') return [200, { projects: this.projects }]
    if (path.startsWith('/projects/')) {
      this.projects = this.projects.filter((p) => !path.endsWith(p.id))
      return [200, { ok: true }]
    }
    if (path === '/collections' && method === 'POST') this.collections.push({ id: 'k9', name: body.name ?? '', syncedAt: 0, files: 0, failed: 0, parts: 0, embedded: 0 })
    if (path === '/collections') return [200, { collections: this.collections }]
    if (path.startsWith('/collections/') && method === 'DELETE') {
      this.collections = this.collections.filter((c) => !path.endsWith(c.id))
      return [200, { ok: true }]
    }
    if (path.startsWith('/collections/')) return [200, { collection: this.collections[0] ?? { id: 'k', name: '', syncedAt: 1, files: 0, failed: 0, parts: 0, embedded: 0 }, items: this.items }]
    if (path === '/files') {
      this.files.push({ id: `file${this.files.length + 1}`, name: body.name ?? '', size: 3, parts: 1, createdAt: 1 })
      return [200, { file: this.files.at(-1) }]
    }
    if (path.startsWith('/studies')) {
      if (method === 'GET' && path === '/studies') return [200, { studies: this.study ? [this.study.study] : [] }]
      const n = /\/items\/(\d+)\/review$/.exec(path)?.[1]
      const known = (body as { known?: boolean }).known
      if (n) this.study = { ...this.study!, items: this.study!.items.map((i) => (i.n === Number(n) ? { ...i, dueAt: known ? Date.now() + 86_400_000 : Date.now() } : i)) }
      return [200, this.study]
    }
    if (path.startsWith('/files/')) return [200, { file: this.files.find((f) => path.endsWith(f.id)), parts: [{ label: 'sayfa 1', text: 'dosyanın metni' }] }]
    if (path === '/images') return [200, { image: { id: `img${++this.images}`, width: 4, height: 3 } }]
    if (path === '/workspaces' && method === 'GET') return [200, { workspaces: [], env: this.env }]
    if (path === '/workspaces') return [200, { workspace: { ...this.workspace, chatId: 'c1' } }]
    if (path === '/workspace-env') return [200, { env: (this.env = { status: 'installing', languages: [] }) }]
    if (path.endsWith('/refresh')) {
      const behind = this.workspace!.behind ?? 0
      this.workspace = { ...this.workspace!, behind: 0 }
      return [200, { behind }]
    }
    if (path.endsWith('/apply')) return this.moved ? [409, { error: { code: 'workspace_conflict' } }] : ((this.workspace = { ...this.workspace!, changes: [] }), [200, { ok: true }])
    if (path.startsWith('/workspaces/')) return [200, { workspace: this.workspace, env: this.env }]
    if (path === '/schedules' && method === 'GET') return [200, { schedules: this.schedules }]
    if (path === '/schedules') return [200, { schedule: {} }]
    if (path.startsWith('/schedules/')) return [200, { ok: true }]
    if (path === '/jobs' && method === 'GET') return [200, { jobs: this.task ? [this.task] : [] }]
    if (path === '/jobs') return [200, { job: (this.task = { ...fakeJob, goal: (body as unknown as Job).goal, kind: (body as unknown as Job).kind }) }]
    if (path.startsWith('/jobs/')) return [200, { job: this.task }]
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
    if (method === 'GET') return [200, { chat: this.chats.find((c) => c.id === id), messages: list, job: this.task?.chatId === id ? this.task : null, workspaceId: this.workspace?.chatId === id ? this.workspace.id : '' }]
    if (path.endsWith('/branch')) return [200, { ok: true }]
    if (body.editOf) this.messages[id] = list.slice(0, list.findIndex((m) => m.id === body.editOf))
    if (regen) this.messages[id] = list.filter((m) => m.id !== target)
    else this.messages[id]!.push(message(`u${++this.n}`, 'user', body.content ?? ''))
    const runId = `r${++this.n}`
    this.messages[id]!.push({ ...message(`a${this.n}`, 'assistant', '', 'running'), runId, model: body.model })
    return [202, { runId }]
  }
}

export const fakeJob: Job = { id: 'g1', chatId: 'c1', goal: 'Rapor', status: 'waiting_plan', limitMinutes: 30, limitCalls: 30, spentMs: 0, calls: 0, steps: [{ n: 1, title: 'Bul', status: 'pending' }, { n: 2, title: 'Yaz', status: 'pending' }], createdAt: 1 }

export function message(id: string, role: 'user' | 'assistant', content: string, status: Message['status'] = 'complete'): Message {
  return { id, role, content, status, createdAt: 1 }
}
