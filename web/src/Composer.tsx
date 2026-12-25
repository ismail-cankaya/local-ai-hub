import { useLayoutEffect, useRef, useState } from 'react'
import { imageUrl, type Assistant, type Collection, type FileInfo, type Image, type Model, type Project, type Prompt, type Skill } from './api'
import { t } from './i18n'
import { clock, useRecorder } from './useRecorder'

export type Added = { image: Image } | { file: FileInfo }

interface Props {
  prompts: Prompt[]
  skills: Skill[]
  assistants: Assistant[]
  assistant: string
  onAssistant: (id: string) => void
  collections: Collection[]
  collection: string
  onCollection: (id: string) => void
  /** null: sohbet açılmış, artık seçilemez. */
  memoryOff: boolean | null
  onMemoryOff: (off: boolean) => void
  projects: Project[]
  project: string
  onProject: (id: string) => void
  models: Model[] | null
  model: string
  onModel: (name: string) => void
  canSend: boolean
  canSearch: boolean
  /** Misafir: web ve araç yok. */
  limited?: boolean
  /** null: seçili model araç çağıramıyor; yoksa söylenecek uyarı ya da boş metin. */
  toolWarning: string | null
  tools: boolean
  onTools: (on: boolean) => void
  canDictate: boolean
  onDictate: (wav: Promise<Blob>) => Promise<string>
  /** Verilmezse sesli sohbet açılamaz. */
  onTalk?: () => void
  attempt: (action: () => Promise<unknown>) => Promise<boolean>
  running: boolean
  onSend: (text: string, images: string[], files: string[], web: boolean, skill: string) => Promise<boolean>
  onAttach: (file: File) => Promise<Added | null>
  onStop: () => void
}

const MAX_IMAGES = 4
const MAX_FILES = 5

export function Composer({ prompts, skills, assistants, assistant, onAssistant, collections, collection, onCollection, memoryOff, onMemoryOff, projects, project, onProject, models, model, onModel, canSend, canSearch, limited = false, toolWarning, tools, onTools, canDictate, onDictate, onTalk, attempt, running, onSend, onAttach, onStop }: Props) {
  const [text, setText] = useState('')
  const [sending, setSending] = useState(false)
  const [images, setImages] = useState<Image[]>([])
  const [files, setFiles] = useState<FileInfo[]>([])
  const [web, setWeb] = useState(false)
  const [skill, setSkill] = useState('')
  const [adding, setAdding] = useState(false)
  const [transcribing, setTranscribing] = useState(false)
  const recorder = useRecorder()
  const area = useRef<HTMLTextAreaElement>(null)
  const hasLink = /https?:\/\/\S/.test(text)
  const canUseWeb = !limited && (canSearch || hasLink)
  const ready = canSend && !running && !sending && !adding && !transcribing && recorder.seconds === null && text.trim() !== ''

  const full = adding || (images.length >= MAX_IMAGES && files.length >= MAX_FILES)

  useLayoutEffect(() => {
    const el = area.current
    if (!el) return
    el.style.height = 'auto'
    el.style.height = `${el.scrollHeight}px`
  }, [text])

  const submit = async () => {
    if (!ready) return
    setSending(true)
    if (await onSend(text.trim(), images.map((i) => i.id), files.map((f) => f.id), web && canUseWeb, skill)) {
      setText('')
      setImages([])
      setFiles([])
      setWeb(false)
      setSkill('')
    }
    setSending(false)
    area.current?.focus()
  }

  const dictate = async () => {
    setTranscribing(true)
    const heard = await onDictate(recorder.stop())
    setTranscribing(false)
    if (heard) setText((now) => (now.trim() ? `${now.trimEnd()} ${heard}` : heard))
    area.current?.focus()
  }

  const add = async (picked: FileList | File[] | undefined) => {
    const all = [...(picked ?? [])]
    const isImage = (f: File) => f.type.startsWith('image/')
    const chosen = [...all.filter(isImage).slice(0, MAX_IMAGES - images.length), ...all.filter((f) => !isImage(f)).slice(0, MAX_FILES - files.length)]
    if (!chosen.length) return
    setAdding(true)
    for (const file of chosen) {
      const added = await onAttach(file)
      if (added && 'image' in added) setImages((list) => [...list, added.image])
      else if (added) setFiles((list) => [...list, added.file])
    }
    setAdding(false)
  }

  return (
    <form
      className="composer"
      onDragOver={(e) => e.preventDefault()}
      onDrop={(e) => {
        e.preventDefault()
        void add(e.dataTransfer.files)
      }}
      onPaste={(e) => {
        // Excel hücreleri hem metin hem resim olarak gelir; metin yeğlenir.
        if (!e.clipboardData.files.length || e.clipboardData.getData?.('text/plain')) return
        e.preventDefault()
        void add(e.clipboardData.files)
      }}
      onSubmit={(e) => {
        e.preventDefault()
        void submit()
      }}
    >
      {images.length > 0 && (
        <div className="images">
          {images.map((i) => (
            <span key={i.id}>
              <img src={imageUrl(i)} alt={t('image.added')} />
              <button type="button" aria-label={t('image.remove')} onClick={() => setImages(images.filter((x) => x !== i))}>×</button>
            </span>
          ))}
        </div>
      )}
      {files.length > 0 && (
        <ul className="files">
          {files.map((f) => (
            <li key={f.id}>
              {f.name}
              <button type="button" aria-label={t('file.remove', { name: f.name })} onClick={() => setFiles(files.filter((x) => x !== f))}>×</button>
            </li>
          ))}
        </ul>
      )}
      <textarea
        ref={area}
        rows={1}
        autoFocus
        aria-label={t('composer.label')}
        placeholder={t('composer.placeholder')}
        value={text}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
            e.preventDefault()
            void submit()
          }
        }}
      />
      <div className="tools">
        <select aria-label={t('composer.model')} value={model} disabled={!models?.length} onChange={(e) => onModel(e.target.value)}>
          {models?.length ? models.map((m) => <option key={m.name} value={m.name}>{m.name}</option>) : <option value="">{t('composer.noModel')}</option>}
        </select>
        <label className={full ? 'attach off' : 'attach'}>
          {t(adding ? 'file.adding' : 'file.add')}
          <input
            type="file"
            multiple
            aria-label={t('file.add')}
            disabled={full}
            onChange={(e) => {
              void add([...(e.target.files ?? [])])
              e.target.value = ''
            }}
          />
        </label>
        {projects.length > 0 && (
          <select aria-label={t('composer.project')} value={project} onChange={(e) => onProject(e.target.value)}>
            <option value="">{t('composer.noProject')}</option>
            {projects.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
        )}
        {assistants.length > 0 && (
          <select aria-label={t('composer.assistant')} value={assistant} onChange={(e) => onAssistant(e.target.value)}>
            <option value="">{t('composer.noAssistant')}</option>
            {assistants.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
          </select>
        )}
        {collections.length > 0 && (
          <select aria-label={t('composer.collection')} value={collection} onChange={(e) => onCollection(e.target.value)}>
            <option value="">{t('composer.noCollection')}</option>
            {collections.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
        )}
        {skills.length > 0 && (
          <select aria-label={t('composer.skill')} value={skill} onChange={(e) => setSkill(e.target.value)}>
            <option value="">{t('composer.noSkill')}</option>
            {skills.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}
          </select>
        )}
        {prompts.length > 0 && (
          <select
            aria-label={t('composer.prompt')}
            value=""
            onChange={(e) => {
              const chosen = prompts.find((p) => p.id === e.target.value)
              if (chosen) setText(text ? `${text}\n${chosen.content}` : chosen.content)
              area.current?.focus()
            }}
          >
            <option value="">{t('composer.prompts')}</option>
            {prompts.map((p) => <option key={p.id} value={p.id}>{p.title}</option>)}
          </select>
        )}
        {canUseWeb && <label className="toggle" title={t(hasLink ? 'web.linkHelp' : 'web.askHelp')}><input type="checkbox" checked={web} onChange={(e) => setWeb(e.target.checked)} />{t(hasLink ? 'web.link' : 'web.ask')}</label>}
        {!limited && <label className="toggle" title={t(toolWarning === null ? 'tools.unsupported' : 'tools.help')}><input type="checkbox" checked={tools && toolWarning !== null} disabled={toolWarning === null} onChange={(e) => onTools(e.target.checked)} />{t('tools.use')}</label>}
        {memoryOff !== null && <label className="toggle" title={t('memory.offHelp')}><input type="checkbox" checked={memoryOff} onChange={(e) => onMemoryOff(e.target.checked)} />{t('memory.off')}</label>}
        {canDictate && (recorder.seconds !== null ? (
          <>
            <span role="status">{t('speech.listening', { time: clock(recorder.seconds) })}</span>
            <button type="button" className="quiet" onClick={() => void dictate()}>{t('speech.finish')}</button>
            <button type="button" className="quiet" onClick={recorder.cancel}>{t('speech.cancel')}</button>
          </>
        ) : transcribing ? (
          <span role="status">{t('speech.transcribing')}</span>
        ) : (
          <button type="button" className="quiet" onClick={() => void attempt(recorder.start)}>{t('speech.dictate')}</button>
        ))}
        {onTalk && !text.trim() && images.length + files.length === 0 && recorder.seconds === null && !transcribing && <button type="button" className="quiet" onClick={onTalk}>{t('talk.start')}</button>}
        {running ? (
          <button type="button" className="stop" onClick={onStop}>{t('composer.stop')}</button>
        ) : (
          <button type="submit" className="send" disabled={!ready}>{t('composer.send')}</button>
        )}
      </div>
      {tools && toolWarning && <p className="help" role="status">{toolWarning}</p>}
    </form>
  )
}
