export type Status = 'running' | 'complete' | 'truncated' | 'cancelled' | 'interrupted' | 'failed'

export interface Chat {
  id: string
  title: string
  model: string
  createdAt: number
  updatedAt: number
  pinned: boolean
  folderId?: string
  assistantId?: string
  collectionId?: string
  projectId?: string
  memoryOff?: boolean
  tags: string[]
}

export type ChatPatch = Partial<Pick<Chat, 'title' | 'pinned' | 'folderId' | 'tags' | 'collectionId' | 'projectId'>>

export interface Folder {
  id: string
  name: string
}

export interface Hit {
  chat: Chat
  excerpt: string
}

export interface Assistant {
  id: string
  name: string
  instructions: string
  model: string
}

export interface Prompt {
  id: string
  title: string
  content: string
}

export interface Image {
  id: string
  width: number
  height: number
}

export interface FileInfo {
  id: string
  name: string
  size: number
  parts: number
  createdAt: number
}

export interface FilePart {
  label: string
  text: string
}

export interface Source {
  n: number
  fileId: string
  name: string
  label: string
  text: string
  /** Yalnızca web sayfasında dolu. */
  url?: string
}

export type Decision = 'once' | 'chat' | 'deny'
export type Level = 'read' | 'network' | 'write' | 'execute' | 'danger'

export interface CallFile {
  id: string
  name: string
  mime: string
  size: number
}

/** Kapalı ortamda çalıştırılacak Python; dosyalar base64. */
export interface PythonJob {
  code: string
  files: { name: string; data: string }[]
  packages: string[]
}

export interface PythonOutcome {
  output: string
  error?: string
  files?: { name: string; data: string }[]
}

export interface ToolCall {
  id: string
  name: string
  level: Level
  arguments: Record<string, unknown>
  status: 'waiting' | 'running' | 'done' | 'denied' | 'failed' | 'cancelled'
  decision?: Decision
  result?: string
  files?: CallFile[]
  createdAt: number
  /** Yalnızca beklerken: "bu sohbette hep" denebilir. */
  canRemember?: boolean
  /** Yalnızca kayıt listesinde. */
  chatId?: string
}

export type JobAction = 'approve' | 'continue' | 'finish' | 'cancel'

export interface Job {
  id: string
  chatId: string
  goal: string
  status: 'planning' | 'waiting_plan' | 'running' | 'paused' | 'reporting' | 'complete' | 'failed' | 'cancelled'
  /** Durduysa time, calls ya da stopped; başarısızsa hata kodu. */
  reason?: string
  limitMinutes: number
  limitCalls: number
  spentMs: number
  calls: number
  /** Kaynak gösteren kaç cümle denetlendi, hangileri kaynağında bulunamadı. */
  review?: { checked: number; weak: string[] }
  steps: { n: number; title: string; status: 'pending' | 'running' | 'done' }[]
  createdAt: number
  kind?: 'task' | 'research'
  /** Araştırma raporu. */
  artifactId?: string
  /** Geç başladıysa asıl zamanı. */
  dueAt?: number
}

export interface NewSchedule {
  kind: 'once' | 'weekly' | 'folder'
  goal: string
  model: string
  minutes: number
  calls: number
  allowWeb: boolean
  /** weekly: günün dakikası ve günler (bit 0 pazar). */
  minute?: number
  weekdays?: number
  /** once: çalışacağı an. */
  nextAt?: number
  folder?: string
}

export interface Schedule extends NewSchedule {
  id: string
  enabled: boolean
  /** Son denemede olan: busy, folder_missing ya da hata kodu. */
  note?: string
  lastChatId?: string
}

export interface Change {
  path: string
  kind: 'added' | 'changed' | 'deleted'
  /** Görülen önerinin özeti; onay bununla gider. */
  hash: string
  binary?: boolean
  added: number
  removed: number
  lines?: { op: ' ' | '+' | '-' | '@'; text: string }[]
}

export interface Workspace {
  id: string
  chatId: string
  title: string
  folder: string
  setup: string
  test: string
  /** Kopyalanmayan dosya ve klasör sayısı. */
  skipped: number
}

export interface WorkspaceState extends Workspace {
  /** Asıl klasörde değişmiş, kopyaya alınabilecek dosya sayısı. */
  behind?: number
  /** Hem asıl klasörde hem kopyada değişmiş dosyalar. */
  clashes?: string[]
  changes: Change[]
  setupState: { status: '' | 'running' | 'done' | 'failed'; output?: string }
}

export interface WorkspaceEnv {
  status: 'no_wsl' | 'missing' | 'installing' | 'ready' | 'failed'
  error?: string
  languages: string[]
}

export interface ToolInfo {
  name: string
  level: Level
  enabled: boolean
}

export interface ConnectionTool {
  name: string
  level: Level
  description: string
  parameters: unknown
  fingerprint: string
  enabled: boolean
  /** Onaylandıktan sonra tanımı değişti. */
  changed: boolean
}

export interface Connection {
  id: string
  name: string
  command?: string
  args?: string[]
  url?: string
  enabled: boolean
  /** Son bağlanma denemesinin hatası. */
  error?: string
  tools: ConnectionTool[]
}

export interface ConnectionInput {
  name: string
  command?: string
  args?: string[]
  url?: string
  secrets?: Record<string, string>
}

const connectionsOf = (r: { connections: Connection[] }) => r.connections

export interface Tools {
  tools: ToolInfo[]
  scores: Score[]
}

export interface Artifact {
  id: string
  chatId: string
  title: string
  /** markdown, html, svg, mermaid, csv ya da bir programlama dili. */
  language: string
  version: number
  content: string
}

export interface ArtifactState {
  artifact: Artifact
  versions: { n: number; note: string; createdAt: number }[]
  edit: { running: boolean; errorCode?: string }
}

export interface WebSearch {
  provider: string
  url?: string
  hasKey: boolean
  ready: boolean
}

export interface Collection {
  id: string
  name: string
  folder?: string
  errorCode?: string
  syncedAt: number
  files: number
  failed: number
  parts: number
  embedded: number
}

export interface Project {
  id: string
  name: string
  instructions: string
  model: string
  collectionId: string
}

export interface Memory {
  id: string
  text: string
  /** Onay bekliyor; henüz kullanılmıyor. */
  suggested: boolean
  createdAt: number
}

export interface Memories {
  memories: Memory[]
  suggest: boolean
}

export interface Item {
  id: string
  path?: string
  name: string
  size: number
  modifiedAt: number
  fileId?: string
  errorCode?: string
}

export interface Reading {
  done: number
  total: number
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
  /** Aynı yerdeki seçenekler (kendisi dahil), eskiden yeniye. */
  siblings?: string[]
  images?: Image[]
  files?: FileInfo[]
  sources?: Source[]
  /** Soruda web araması istendi. */
  web?: boolean
  /** Soruda araçlar açıktı. */
  tools?: boolean
  /** Soruyla seçilen becerinin adı. */
  skill?: string
  calls?: ToolCall[]
  /** Belgede asistana yazıldığı için modele verilmeyen cümleler. */
  flagged?: { name: string; label: string; text: string }[]
  /** Cevap için internete giden metin. */
  searchQuery?: string
  /** Uzun belgenin okunan parçaları; total sıfırsa okuma yok. */
  reading?: Reading
}

export interface Model {
  name: string
  sizeBytes: number
  /** Araç çağırabilir. */
  tools?: boolean
  /** Yalnızca arama vektörü üretir, sohbet edemez. */
  embedding?: boolean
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

export interface ModelContext {
  tokens: number
  usual: number
  /** extra: varsayılana göre fazladan bellek, bayt. */
  choices: { tokens: number; extra: number }[]
}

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

export interface Score {
  model: string
  passed: number
  total: number
  outputTokens: number
  durationMs: number
  createdAt: number
}

export interface Evals {
  job: { kind: 'exam' | 'tools' | 'compare'; models: string[]; running: boolean; cancelled: boolean; answers: EvalAnswer[] } | null
  scores: Score[]
  toolScores: Score[]
}

export interface Session {
  local: boolean
  paired: boolean
  /** Süresi biten kişi hiçbir şey açamaz. */
  expired?: boolean
  user?: Person
}

/** Tekrar kullanılan iş tarifi. */
export interface Skill {
  id: string
  name: string
  description: string
  steps: string
  /** Model araçlar açıkken kendisi seçebilir. */
  auto: boolean
}

export interface BridgeState {
  paired: boolean
  device?: string
  /** Hata kodu: eşleşme var ama şu an kullanılamıyor. */
  problem?: string
}

/** Yerel modeli anahtarla kullanan uygulama. */
export interface App {
  id: string
  name: string
  /** Boş: bütün modeller. */
  models: string[]
  /** Boş: hiçbiri. */
  pools: string[]
  dailyLimit: number
  createdAt: number
  lastUsedAt: number
  today: number
  failed: number
  tokens: number
}

export interface Apps {
  apps: App[]
  port: number
  host?: string
  /** Yalnızca anahtar üretilen cevapta gelir. */
  token?: string
}

export interface AppCall {
  kind: string
  model: string
  errorCode?: string
  promptTokens: number
  outputTokens: number
  durationMs: number
  createdAt: number
}

export interface Person {
  id: string
  name: string
  role: 'owner' | 'member' | 'guest'
  /** Boş: bütün modeller. */
  models: string[]
  dailyLimit: number
  /** 0: süresiz. */
  expiresAt: number
  usedToday: number
}

export interface Share {
  id: string
  chatId: string
  title: string
  createdAt: number
  expiresAt: number
}

export interface SharedChat {
  title: string
  createdAt: number
  expiresAt: number
  messages: { role: string; content: string }[]
}

export interface Device {
  id: string
  name: string
  createdAt: number
  lastSeenAt: number
  userId?: string
}

export interface Update {
  version: string
  enabled: boolean
  latest?: string
  checked: boolean
  phase: '' | 'downloading' | 'waiting' | 'switching'
  done: number
  total: number
  errorCode?: string
  failed?: { version: string; at: number }
}

export interface Backup {
  name: string
  kind: 'gunluk' | 'elle' | 'guncelleme-oncesi' | 'geri-yukleme-oncesi'
  sizeBytes: number
  createdAt: number
}

export interface Remote {
  host: string
  port: string
  tailscale: { installed: boolean; running: boolean; host: string; https: boolean; serving: boolean; funnel: boolean }
}

export interface Pairing {
  code: string
  expiresAt: number
  url: string
  qr: { size: number; path: string }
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

export const imageUrl = (image: Image) => `/api/v1/images/${image.id}`

/** Servis bu cihazı artık tanımadığında ya da süresi dolduğunda yayımlanır. */
export const UNPAIRED = 'hub:unpaired'

export type HelperKind = 'speech-program' | 'speech-model' | 'voice-program' | 'voice' | 'image-program' | 'image-model' | 'image-upscaler' | 'python-packages'

export interface PictureSettings {
  prompt: string
  model: string
  width: number
  height: number
  /** Sıfır: rastgele. */
  seed: number
}

export interface PictureEdit {
  kind: 'edit' | 'upscale'
  source: string
  prompt?: string
  /** Beyaz yerleri değişecek PNG, base64. */
  mask?: string
}

export interface Picture extends PictureSettings {
  id: string
  kind: 'create' | 'edit' | 'upscale'
  /** Düzenlenen görsel. */
  sourceId?: string
  status: Status | 'queued'
  imageId?: string
  errorCode?: string
  durationMs?: number
  createdAt: number
  step?: number
  steps?: number
}

export interface Helpers {
  items: { id: 'whisper' | 'whisper-turbo' | 'whisper-medium' | 'whisper-small' | 'sherpa' | 'voice-fettah' | 'voice-fahrettin' | 'voice-dfki' | 'sd' | 'flux2-klein' | 'z-image' | 'upscaler' | 'python-data'; kind: HelperKind; sizeBytes: number; installed: boolean }[]
  downloads: Download[]
}

export type HelperId = Helpers['items'][number]['id']

export interface Voice {
  voice: string
  speed: number
  ready: boolean
}

export interface Speech {
  ready: boolean
  model: string
  sentences: { text: string; recorded: boolean }[]
  results: { model: HelperId; errorRate: number; seconds: number; audioSeconds: number; heard: { sentence: number; text: string }[]; at: string }[]
}

export const codeOf = (e: unknown) => (e instanceof ApiError ? e.code : 'unknown')

async function request<T>(path: string, body?: unknown, method = 'POST'): Promise<T> {
  let res: Response
  const audio = body instanceof Blob
  try {
    res = await fetch(`/api/v1${path}`, body === undefined ? undefined : {
      method,
      headers: { 'Content-Type': audio ? 'audio/wav' : 'application/json' },
      body: audio ? body : JSON.stringify(body),
    })
  } catch {
    throw new ApiError('network')
  }
  const data = await res.json().catch(() => null)
  if (res.status === 401 || data?.error?.code === 'access_expired') dispatchEvent(new Event(UNPAIRED))
  if (!res.ok || data === null) throw new ApiError(data?.error?.code ?? 'unknown')
  return data as T
}

/** Ses döner; okunacak cümle kalmadıysa null. */
async function sound(path: string, signal: AbortSignal): Promise<ArrayBuffer | null> {
  const res = await fetch(`/api/v1${path}`, { signal }).catch(() => { throw new ApiError('network') })
  if (res.status === 204) return null
  if (!res.ok) throw new ApiError((await res.json().catch(() => null))?.error?.code ?? 'unknown')
  return res.arrayBuffer()
}

/** Belgeyi istenen biçimde indirir; hata sayfa değişmeden bildirilir. */
export async function downloadFile(path: string) {
  const res = await fetch(`/api/v1${path}`).catch(() => { throw new ApiError('network') })
  if (!res.ok) throw new ApiError((await res.json().catch(() => null))?.error?.code ?? 'unknown')
  const name = /filename\*=utf-8''([^;]+)/i.exec(res.headers.get('Content-Disposition') ?? '')?.[1]
  saveBlob(await res.blob(), name ? decodeURIComponent(name) : /filename="?([^";]+)/.exec(res.headers.get('Content-Disposition') ?? '')?.[1] ?? 'belge')
}

export function saveBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  Object.assign(document.createElement('a'), { href: url, download: name }).click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

export const documentFormats = ['docx', 'pdf', 'pptx'] as const

export type StudyKind = 'cards' | 'questions' | 'summary'

export interface Study {
  id: string
  fileId: string
  fileName: string
  kind: StudyKind
  model: string
  wanted: number
  count: number
  due: number
  dropped: number
  status: Status
  errorCode?: string
  createdAt: number
}

/** quote, notun part numaralı bölümünde aynen geçer. */
export interface StudyItem {
  n: number
  question: string
  answer: string
  options?: string[]
  part: number
  label: string
  quote: string
  box: number
  dueAt: number
}

export const api = {
  studies: () => request<{ studies: Study[] }>('/studies').then((r) => r.studies),
  addStudy: (s: { fileId: string; kind: StudyKind; model: string; count: number }) => request<{ study: Study }>('/studies', s).then((r) => r.study),
  study: (id: string) => request<{ study: Study; items: StudyItem[] }>(`/studies/${encodeURIComponent(id)}`),
  cancelStudy: (id: string) => request(`/studies/${id}/cancel`, {}),
  deleteStudy: (id: string) => request(`/studies/${id}`, {}, 'DELETE'),
  reviewStudy: (id: string, n: number, known: boolean) => request(`/studies/${id}/items/${n}/review`, { known }),
  studySentence: (id: string, n: number, signal: AbortSignal) => sound(`/studies/${id}/speech?n=${n}`, signal),
  health: () => request<Health>('/health'),
  models: () => request<{ models: Model[] }>('/models').then((r) => r.models),
  chats: () => request<{ chats: Chat[] }>('/chats').then((r) => r.chats),
  chat: (id: string) => request<{ chat: Chat; messages: Message[]; job?: Job | null; workspaceId?: string }>(`/chats/${encodeURIComponent(id)}`),
  createChat: (model: string, choice?: { assistantId?: string; collectionId?: string; projectId?: string; memoryOff?: boolean }) => request<{ chat: Chat }>('/chats', { model, ...choice }).then((r) => r.chat),
  send: (id: string, content: string, model: string, extra?: { editOf?: string; images?: string[]; files?: string[]; web?: boolean; tools?: boolean; spoken?: boolean; skill?: string }) => request<{ runId: string }>(`/chats/${id}/messages`, { content, model, ...extra }),
  addImage: (data: string) => request<{ image: Image }>('/images', { data }).then((r) => r.image),
  addFile: (name: string, data: string) => request<{ file: FileInfo }>('/files', { name, data }).then((r) => r.file),
  file: (id: string) => request<{ file: FileInfo; parts: FilePart[] }>(`/files/${encodeURIComponent(id)}`),
  collections: () => request<{ collections: Collection[] }>('/collections').then((r) => r.collections),
  addCollection: (name: string, folder: string) => request<{ collection: Collection }>('/collections', folder ? { name, folder } : { name }).then((r) => r.collection),
  deleteCollection: (id: string) => request(`/collections/${id}`, {}, 'DELETE'),
  collection: (id: string) => request<{ collection: Collection; items: Item[] }>(`/collections/${id}`),
  artifacts: (chatId: string) => request<{ artifacts: Artifact[] }>(`/chats/${chatId}/artifacts`).then((r) => r.artifacts),
  addArtifact: (a: { chatId: string; title: string; language: string; content: string }) => request<{ artifact: Artifact }>('/artifacts', a).then((r) => r.artifact),
  artifact: (id: string) => request<ArtifactState>(`/artifacts/${id}`),
  version: (id: string, n: number) => request<{ version: { content: string } }>(`/artifacts/${id}/versions/${n}`).then((r) => r.version),
  addVersion: (id: string, base: number, content: string, note?: string) => request<ArtifactState>(`/artifacts/${id}/versions`, { base, content, note }),
  editArtifact: (id: string, edit: { base: number; from: number; to: number; request: string; model: string }) => request<ArtifactState>(`/artifacts/${id}/edit`, edit),
  cancelEdit: (id: string) => request(`/artifacts/${id}/edit/cancel`, {}),
  deleteArtifact: (id: string) => request(`/artifacts/${id}`, {}, 'DELETE'),
  webSearch: () => request<WebSearch>('/web-search'),
  saveWebSearch: (s: { provider: string; url?: string; key?: string }) => request<WebSearch>('/web-search', s),
  helpers: () => request<Helpers>('/helpers'),
  installHelper: (name: string) => request<Helpers>('/helpers', { name }),
  cancelHelper: (name: string) => request<Helpers>('/helpers/cancel', { name }),
  removeHelper: (id: string) => request<Helpers>(`/helpers/${id}`, {}, 'DELETE'),
  speech: () => request<Speech>('/speech'),
  setSpeech: (model: string) => request<Speech>('/speech', { model }),
  transcribe: (wav: Blob) => request<{ text: string }>('/speech/transcribe', wav).then((r) => r.text),
  recordSentence: (n: number, wav: Blob) => request<Speech>(`/speech/test/${n}`, wav),
  measureSpeech: (model: string) => request<Speech>('/speech/test', { model }),
  pictures: (before?: number) => request<{ models: string[]; canEdit: boolean; canUpscale: boolean; pictures: Picture[]; more: boolean }>(`/pictures${before ? `?before=${before}` : ''}`),
  startPicture: (settings: PictureSettings | PictureEdit) => request<unknown>('/pictures', settings),
  cancelPicture: (id: string) => request<unknown>(`/pictures/${id}/cancel`, {}),
  deletePicture: (id: string) => request<unknown>(`/pictures/${id}`, {}, 'DELETE'),
  voice: () => request<Voice>('/voice'),
  setVoice: (v: { voice: string; speed: number }) => request<Voice>('/voice', v),
  sampleVoice: (signal: AbortSignal) => sound('/voice/sample', signal),
  sentence: (chatId: string, messageId: string, n: number, signal: AbortSignal) => sound(`/chats/${chatId}/messages/${messageId}/speech?n=${n}`, signal),
  memories: () => request<Memories>('/memories'),
  saveMemory: (text: string, id?: string) => request<Memories>('/memories', { id, text }),
  deleteMemory: (id: string) => request<Memories>(`/memories/${id}`, {}, 'DELETE'),
  setMemorySuggestions: (suggest: boolean) => request<Memories>('/memories/settings', { suggest }),
  projects: () => request<{ projects: Project[] }>('/projects').then((r) => r.projects),
  saveProject: (p: Omit<Project, 'id' | 'collectionId'> & { id?: string; folder?: string }) => request<{ project: Project }>('/projects', p).then((r) => r.project),
  deleteProject: (id: string) => request(`/projects/${id}`, {}, 'DELETE'),
  addItem: (id: string, name: string, data: string) => request(`/collections/${id}/files`, { name, data }),
  deleteItem: (id: string, item: string) => request(`/collections/${id}/items/${item}`, {}, 'DELETE'),
  selectBranch: (id: string, messageId: string) => request(`/chats/${id}/branch`, { messageId }),
  updateChat: (id: string, patch: ChatPatch) => request(`/chats/${id}`, patch, 'PATCH'),
  trashChat: (id: string) => request(`/chats/${id}`, {}, 'DELETE'),
  trash: () => request<{ chats: Chat[] }>('/trash').then((r) => r.chats),
  restoreChat: (id: string) => request(`/trash/${id}/restore`, {}),
  deleteChat: (id: string) => request(`/trash/${id}`, {}, 'DELETE'),
  search: (q: string) => request<{ hits: Hit[] }>(`/search?q=${encodeURIComponent(q)}`).then((r) => r.hits),
  folders: () => request<{ folders: Folder[] }>('/folders').then((r) => r.folders),
  addFolder: (name: string) => request<{ folder: Folder }>('/folders', { name }).then((r) => r.folder),
  renameFolder: (id: string, name: string) => request(`/folders/${id}`, { name }, 'PATCH'),
  deleteFolder: (id: string) => request(`/folders/${id}`, {}, 'DELETE'),
  assistants: () => request<{ assistants: Assistant[] }>('/assistants').then((r) => r.assistants),
  saveAssistant: (a: Omit<Assistant, 'id'> & { id?: string }) => request<{ assistants: Assistant[] }>('/assistants', a).then((r) => r.assistants),
  deleteAssistant: (id: string) => request<{ assistants: Assistant[] }>(`/assistants/${id}`, {}, 'DELETE').then((r) => r.assistants),
  instructions: () => request<{ text: string }>('/instructions').then((r) => r.text),
  setInstructions: (text: string) => request<{ text: string }>('/instructions', { text }).then((r) => r.text),
  prompts: () => request<{ prompts: Prompt[] }>('/prompts').then((r) => r.prompts),
  savePrompt: (p: Omit<Prompt, 'id'> & { id?: string }) => request<{ prompts: Prompt[] }>('/prompts', p).then((r) => r.prompts),
  deletePrompt: (id: string) => request<{ prompts: Prompt[] }>(`/prompts/${id}`, {}, 'DELETE').then((r) => r.prompts),
  regenerate: (id: string, messageId: string, model: string) =>
    request<{ runId: string }>(`/chats/${id}/messages/${messageId}/regenerate`, { model }),
  resources: () => request<Resources>('/system/resources'),
  modelContext: (model: string) => request<ModelContext>(`/models/context?model=${encodeURIComponent(model)}`),
  setModelContext: (model: string, tokens: number) => request('/models/context', { model, tokens }),
  releaseGpu: () => request('/system/release-gpu', {}),
  loadModel: (model: string) => request('/models/load', { model }),
  session: () => request<Session>('/session'),
  claim: (code: string, name: string) => request('/pairing/claim', { code, name }),
  devices: () => request<{ devices: Device[] }>('/devices').then((r) => r.devices),
  revoke: (id: string) => request<{ devices: Device[] }>('/devices/revoke', { id }).then((r) => r.devices),
  remote: () => request<Remote>('/remote'),
  setRemote: (host: string) => request<Remote>('/remote', { host }),
  testRemote: () => request('/remote/test', {}),
  startPairing: (userId = '') => request<Pairing>('/pairing', { userId }),
  users: () => request<{ users: Person[] }>('/users').then((r) => r.users),
  saveUser: (p: { id?: string; name: string; role: string; models: string[]; dailyLimit: number; days?: number }) => request<{ users: Person[] }>('/users', p).then((r) => r.users),
  closeUser: (id: string) => request<{ users: Person[] }>(`/users/${id}/close`, {}).then((r) => r.users),
  deleteUser: (id: string) => request<{ users: Person[] }>(`/users/${id}`, {}, 'DELETE').then((r) => r.users),
  skills: () => request<{ skills: Skill[] }>('/skills').then((r) => r.skills),
  saveSkill: (s: Omit<Skill, 'id'> & { id?: string }) => request<{ skills: Skill[] }>('/skills', s).then((r) => r.skills),
  deleteSkill: (id: string) => request<{ skills: Skill[] }>(`/skills/${id}`, {}, 'DELETE').then((r) => r.skills),
  bridge: () => request<BridgeState>('/bridge'),
  pairBridge: (code: string, port: number) => request<{ check: string }>('/bridge/pair', { code, port }).then((r) => r.check),
  confirmBridge: () => request<BridgeState>('/bridge/confirm', {}),
  forgetBridge: () => request<BridgeState>('/bridge', {}, 'DELETE'),
  apps: () => request<Apps>('/apps'),
  saveApp: (a: Pick<App, 'name' | 'models' | 'pools' | 'dailyLimit'> & { id?: string }) => request<Apps>('/apps', a),
  deleteApp: (id: string) => request<Apps>(`/apps/${id}`, {}, 'DELETE'),
  appCalls: (id: string) => request<{ calls: AppCall[] }>(`/apps/${id}/calls`).then((r) => r.calls),
  shares: () => request<{ shares: Share[] }>('/shares').then((r) => r.shares),
  share: (chatId: string, days: number) => request<{ path: string; url?: string }>(`/chats/${chatId}/share`, { days }),
  unshare: (id: string) => request(`/shares/${id}`, {}, 'DELETE'),
  shared: (token: string) => request<SharedChat>(`/shared/${token}`),
  update: () => request<Update>('/update'),
  checkUpdate: () => request<Update>('/update/check', {}),
  installUpdate: () => request<Update>('/update/install', {}),
  backups: () => request<{ folder: string; backups: Backup[] }>('/backups'),
  createBackup: () => request<{ folder: string; backups: Backup[] }>('/backups', {}),
  restoreBackup: (name: string) => request('/backups/restore', { name }),
  evals: () => request<Evals>('/evals'),
  startEval: (models: string[], prompt?: string, tools?: boolean) => request<Evals>('/evals', { models, ...(prompt && { prompt }), ...(tools && { tools }) }),
  cancelEval: () => request<Evals>('/evals/cancel', {}),
  downloads: () => request<{ downloads: Download[] }>('/downloads').then((r) => r.downloads),
  download: (name: string) => request<{ downloads: Download[] }>('/models', { name }).then((r) => r.downloads),
  cancelDownload: (name: string) => request<{ downloads: Download[] }>('/downloads/cancel', { name }).then((r) => r.downloads),
  deleteModel: (name: string) => request(`/models?name=${encodeURIComponent(name)}`, {}, 'DELETE'),
  cancel: (runId: string) => request(`/runs/${runId}/cancel`, {}),
  decide: (runId: string, callId: string, decision: Decision) => request(`/runs/${runId}/calls/${callId}`, { decision }),
  claimJob: (id: string) => request<{ job: PythonJob }>(`/sandbox/jobs/${id}/claim`, {}).then((r) => r.job),
  finishJob: (id: string, outcome: PythonOutcome) => request(`/sandbox/jobs/${id}/result`, outcome),
  jobs: () => request<{ jobs: Job[] }>('/jobs').then((r) => r.jobs),
  createJob: (job: { kind: 'task' | 'research'; goal: string; model: string; askPlan: boolean; allowWeb: boolean; minutes: number; calls: number }) => request<{ job: Job }>('/jobs', job).then((r) => r.job),
  decideJob: (id: string, action: JobAction, steps?: string[]) => request(`/jobs/${id}`, { action, ...(steps && { steps }) }),
  schedules: () => request<{ schedules: Schedule[] }>('/schedules').then((r) => r.schedules),
  addSchedule: (s: NewSchedule) => request('/schedules', s),
  editSchedule: (id: string, s: NewSchedule) => request(`/schedules/${id}`, s, 'PUT'),
  enableSchedule: (id: string, enabled: boolean) => request(`/schedules/${id}`, { enabled }, 'PATCH'),
  deleteSchedule: (id: string) => request(`/schedules/${id}`, {}, 'DELETE'),
  workspaces: () => request<{ workspaces: Workspace[]; env: WorkspaceEnv }>('/workspaces'),
  createWorkspace: (w: { folder: string; model: string; setup: string; test: string }) => request<{ workspace: Workspace }>('/workspaces', w).then((r) => r.workspace),
  workspace: (id: string) => request<{ workspace: WorkspaceState; env: WorkspaceEnv }>(`/workspaces/${id}`),
  setWorkspaceCommands: (id: string, commands: { setup: string; test: string }) => request(`/workspaces/${id}`, commands, 'PATCH'),
  applyWorkspace: (id: string, files: { path: string; hash: string }[]) => request(`/workspaces/${id}/apply`, { files }),
  discardWorkspace: (id: string, paths: string[]) => request(`/workspaces/${id}/discard`, { paths }),
  refreshWorkspace: (id: string) => request<{ behind: number; clashes?: string[] }>(`/workspaces/${id}/refresh`, {}),
  prepareWorkspace: (id: string) => request(`/workspaces/${id}/setup`, {}),
  installWorkspaceEnv: (languages: string[]) => request('/workspace-env', { languages }),
  tools: () => request<Tools>('/tools'),
  setTool: (name: string, enabled: boolean) => request<Tools>('/tools', { name, enabled }),
  connections: () => request<{ connections: Connection[] }>('/connections').then(connectionsOf),
  saveConnection: (input: ConnectionInput) => request<{ connections: Connection[] }>('/connections', input).then(connectionsOf),
  refreshConnection: (id: string) => request<{ connections: Connection[] }>(`/connections/${id}/refresh`, {}).then(connectionsOf),
  enableConnection: (id: string, enabled: boolean) => request<{ connections: Connection[] }>(`/connections/${id}/enabled`, { enabled }).then(connectionsOf),
  approveTool: (id: string, name: string, fingerprint: string) => request<{ connections: Connection[] }>(`/connections/${id}/tools`, { name, fingerprint }).then(connectionsOf),
  deleteConnection: (id: string) => request<{ connections: Connection[] }>(`/connections/${id}`, {}, 'DELETE').then(connectionsOf),
  toolCalls: (before?: number) => request<{ calls: ToolCall[]; more: boolean }>(`/tool-calls${before ? `?before=${before}` : ''}`),
}

export interface StreamHandlers {
  onText: (text: string) => void
  onState: (state: { queued: boolean; reading?: Reading; sources?: Source[]; searchQuery?: string; calls?: ToolCall[] }) => void
  onDone: (status: Status, errorCode?: string) => void
  onLost: () => void
}

/** Cevabı izler. Kopan bağlantıyı tarayıcı yeniler; her bağlantı metnin tamamıyla başlar. */
export function followRun(runId: string, h: StreamHandlers): () => void {
  const es = new EventSource(`/api/v1/runs/${runId}/stream`)
  let text = ''
  const on = <T,>(name: string, fn: (data: T) => void) =>
    es.addEventListener(name, (e) => fn(JSON.parse((e as MessageEvent<string>).data) as T))
  on<{ content: string; queued?: boolean; reading?: Reading; sources?: Source[]; searchQuery?: string; calls?: ToolCall[] | null }>('snapshot', (d) => {
    h.onState({ queued: d.queued ?? false, reading: d.reading, sources: d.sources ?? undefined, searchQuery: d.searchQuery, calls: d.calls ?? undefined })
    h.onText((text = d.content))
  })
  on<{ queued: boolean; reading?: Reading; sources?: Source[]; searchQuery?: string; calls?: ToolCall[] | null }>('state', (d) => h.onState({ ...d, sources: d.sources ?? undefined, calls: d.calls ?? undefined }))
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
