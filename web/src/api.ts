export type Status = 'running' | 'complete' | 'truncated' | 'cancelled' | 'interrupted' | 'failed'

export interface Chat {
  id: string
  title: string
  model: string
  createdAt: number
  updatedAt: number
}

export interface Message {
  id: string
  parentId?: string
  role: 'user' | 'assistant'
  content: string
  status: Status
  errorCode?: string
  runId?: string
  model?: string
  createdAt: number
  queued?: boolean
}

export interface Model {
  name: string
  sizeBytes: number
}

export interface Download {
  name: string
  status: 'running' | 'complete' | 'cancelled' | 'failed'
  errorCode?: string
  total: number
  completed: number
}

export interface Resources {
  gpus: { name: string; total: number; used: number; powerLimit?: number }[]
  memory: { total: number; free: number }
  disk: { path: string; free: number; total: number }
  limits: { gpu: number; any: number }
  onBattery: boolean
  loaded: { name: string; size: number; onGpu: number }[]
}

export type Fit = 'gpu' | 'shared' | 'tooBig'

export const fitOf = (size: number, limits: Resources['limits']): Fit =>
  size <= limits.gpu ? 'gpu' : size <= limits.any ? 'shared' : 'tooBig'

export interface EvalAnswer {
  model: string
  questionId?: string
  topic?: string
  prompt: string
  text: string
  done: boolean
  passed?: boolean
  errorCode?: string
  outputTokens: number
  durationMs: number
}

export interface Evals {
  job: { kind: 'exam' | 'compare'; models: string[]; running: boolean; cancelled: boolean; answers: EvalAnswer[] } | null
  scores: { model: string; passed: number; total: number; outputTokens: number; durationMs: number; createdAt: number }[]
}

export interface Health {
  version: string
  engine: { name: string; ok: boolean; version: string; errorCode?: string }
}

export class ApiError extends Error {
  constructor(public code: string) {
    super(code)
  }
}

export const codeOf = (e: unknown) => (e instanceof ApiError ? e.code : 'unknown')

async function request<T>(path: string, body?: unknown, method = 'POST'): Promise<T> {
  let res: Response
  try {
    res = await fetch(`/api/v1${path}`, body === undefined ? undefined : {
      method,
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    })
  } catch {
    throw new ApiError('network')
  }
  const data = await res.json().catch(() => null)
  if (!res.ok || data === null) throw new ApiError(data?.error?.code ?? 'unknown')
  return data as T
}

export const api = {
  health: () => request<Health>('/health'),
  models: () => request<{ models: Model[] }>('/models').then((r) => r.models),
  chats: () => request<{ chats: Chat[] }>('/chats').then((r) => r.chats),
  chat: (id: string) => request<{ chat: Chat; messages: Message[] }>(`/chats/${encodeURIComponent(id)}`),
  createChat: (model: string) => request<{ chat: Chat }>('/chats', { model }).then((r) => r.chat),
  send: (id: string, content: string, model: string) => request<{ runId: string }>(`/chats/${id}/messages`, { content, model }),
  regenerate: (id: string, messageId: string, model: string) =>
    request<{ runId: string }>(`/chats/${id}/messages/${messageId}/regenerate`, { model }),
  resources: () => request<Resources>('/system/resources'),
  releaseGpu: () => request('/system/release-gpu', {}),
  loadModel: (model: string) => request('/models/load', { model }),
  evals: () => request<Evals>('/evals'),
  startEval: (models: string[], prompt?: string) => request<Evals>('/evals', prompt ? { prompt, models } : { models }),
  cancelEval: () => request<Evals>('/evals/cancel', {}),
  downloads: () => request<{ downloads: Download[] }>('/downloads').then((r) => r.downloads),
  download: (name: string) => request<{ downloads: Download[] }>('/models', { name }).then((r) => r.downloads),
  cancelDownload: (name: string) => request<{ downloads: Download[] }>('/downloads/cancel', { name }).then((r) => r.downloads),
  deleteModel: (name: string) => request(`/models?name=${encodeURIComponent(name)}`, {}, 'DELETE'),
  cancel: (runId: string) => request(`/runs/${runId}/cancel`, {}),
}

export interface StreamHandlers {
  onText: (text: string) => void
  onQueued: (queued: boolean) => void
  onDone: (status: Status, errorCode?: string) => void
  onLost: () => void
}

/** Cevabı izler. Kopan bağlantıyı tarayıcı yeniler; her bağlantı metnin tamamıyla başlar. */
export function followRun(runId: string, h: StreamHandlers): () => void {
  const es = new EventSource(`/api/v1/runs/${runId}/stream`)
  let text = ''
  const on = <T,>(name: string, fn: (data: T) => void) =>
    es.addEventListener(name, (e) => fn(JSON.parse((e as MessageEvent<string>).data) as T))
  on<{ content: string; queued?: boolean }>('snapshot', (d) => {
    h.onQueued(d.queued ?? false)
    h.onText((text = d.content))
  })
  on<{ queued: boolean }>('state', (d) => h.onQueued(d.queued))
  on<{ text: string }>('delta', (d) => h.onText((text += d.text)))
  on<{ status: Status; errorCode?: string }>('done', (d) => {
    es.close()
    h.onDone(d.status, d.errorCode)
  })
  es.addEventListener('error', () => {
    if (es.readyState === EventSource.CLOSED) h.onLost()
  })
  return () => es.close()
}
