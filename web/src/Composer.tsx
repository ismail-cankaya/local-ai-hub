import { useLayoutEffect, useRef, useState } from 'react'
import { imageUrl, type Assistant, type Image, type Model, type Prompt } from './api'
import { t } from './i18n'

interface Props {
  prompts: Prompt[]
  assistants: Assistant[]
  assistant: string
  onAssistant: (id: string) => void
  models: Model[] | null
  model: string
  onModel: (name: string) => void
  canSend: boolean
  running: boolean
  onSend: (text: string, images: string[]) => Promise<boolean>
  onImage: (file: File) => Promise<Image | null>
  onStop: () => void
}

const MAX_IMAGES = 4

export function Composer({ prompts, assistants, assistant, onAssistant, models, model, onModel, canSend, running, onSend, onImage, onStop }: Props) {
  const [text, setText] = useState('')
  const [sending, setSending] = useState(false)
  const [images, setImages] = useState<Image[]>([])
  const [adding, setAdding] = useState(false)
  const area = useRef<HTMLTextAreaElement>(null)
  const ready = canSend && !running && !sending && !adding && text.trim() !== ''

  useLayoutEffect(() => {
    const el = area.current
    if (!el) return
    el.style.height = 'auto'
    el.style.height = `${el.scrollHeight}px`
  }, [text])

  const submit = async () => {
    if (!ready) return
    setSending(true)
    if (await onSend(text.trim(), images.map((i) => i.id))) {
      setText('')
      setImages([])
    }
    setSending(false)
    area.current?.focus()
  }

  const add = async (files: FileList | File[] | undefined) => {
    const chosen = [...(files ?? [])].filter((f) => f.type.startsWith('image/')).slice(0, MAX_IMAGES - images.length)
    if (!chosen.length) return
    setAdding(true)
    for (const file of chosen) {
      const image = await onImage(file)
      if (image) setImages((list) => [...list, image])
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
        if (e.clipboardData.files.length) e.preventDefault()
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
        <label className={images.length >= MAX_IMAGES || adding ? 'attach off' : 'attach'}>
          {t(adding ? 'image.adding' : 'image.add')}
          <input
            type="file"
            accept="image/*"
            multiple
            aria-label={t('image.add')}
            disabled={images.length >= MAX_IMAGES || adding}
            onChange={(e) => {
              void add([...(e.target.files ?? [])])
              e.target.value = ''
            }}
          />
        </label>
        {assistants.length > 0 && (
          <select aria-label={t('composer.assistant')} value={assistant} onChange={(e) => onAssistant(e.target.value)}>
            <option value="">{t('composer.noAssistant')}</option>
            {assistants.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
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
        {running ? (
          <button type="button" className="stop" onClick={onStop}>{t('composer.stop')}</button>
        ) : (
          <button type="submit" className="send" disabled={!ready}>{t('composer.send')}</button>
        )}
      </div>
    </form>
  )
}
