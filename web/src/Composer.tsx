import { useLayoutEffect, useRef, useState } from 'react'
import type { Assistant, Model, Prompt } from './api'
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
  onSend: (text: string) => Promise<boolean>
  onStop: () => void
}

export function Composer({ prompts, assistants, assistant, onAssistant, models, model, onModel, canSend, running, onSend, onStop }: Props) {
  const [text, setText] = useState('')
  const [sending, setSending] = useState(false)
  const area = useRef<HTMLTextAreaElement>(null)
  const ready = canSend && !running && !sending && text.trim() !== ''

  useLayoutEffect(() => {
    const el = area.current
    if (!el) return
    el.style.height = 'auto'
    el.style.height = `${el.scrollHeight}px`
  }, [text])

  const submit = async () => {
    if (!ready) return
    setSending(true)
    if (await onSend(text.trim())) setText('')
    setSending(false)
    area.current?.focus()
  }

  return (
    <form
      className="composer"
      onSubmit={(e) => {
        e.preventDefault()
        void submit()
      }}
    >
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
