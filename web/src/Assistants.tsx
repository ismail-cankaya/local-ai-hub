import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, codeOf, type Assistant, type Model, type Prompt } from './api'
import { errorText, t } from './i18n'
import { SkillList } from './Skills'

export const LIMIT = 4000
export type Attempt = (action: () => Promise<unknown>) => Promise<boolean>

export function AssistantsPage({ models }: { models: Model[] | null }) {
  const [failure, setFailure] = useState<string | null>(null)
  const attempt: Attempt = useCallback(async (action) => {
    setFailure(null)
    try {
      await action()
      return true
    } catch (e) {
      setFailure(codeOf(e))
      return false
    }
  }, [])
  return (
    <main className="page">
      <div className="column">
        <h1>{t('assistants.title')}</h1>
        <p className="lead">{t('assistants.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        <AssistantList models={models} attempt={attempt} />
        <h2>{t('instructions.title')}</h2>
        <Instructions attempt={attempt} />
        <h2>{t('skills.title')}</h2>
        <p className="help">{t('skills.lead')}</p>
        <SkillList attempt={attempt} />
        <h2>{t('prompts.title')}</h2>
        <p className="help">{t('prompts.lead')}</p>
        <PromptList attempt={attempt} />
      </div>
    </main>
  )
}

function AssistantList({ models, attempt }: { models: Model[] | null; attempt: Attempt }) {
  const [list, setList] = useState<Assistant[]>([])
  const [editing, setEditing] = useState<string | null>(null)
  useEffect(() => void attempt(async () => setList(await api.assistants())), [attempt])
  const save = async (a: Omit<Assistant, 'id'> & { id?: string }) => {
    if (await attempt(async () => setList(await api.saveAssistant(a)))) setEditing(null)
  }
  const form = (a?: Assistant) => <AssistantForm key={a?.id ?? 'new'} assistant={a} models={models} onSave={save} onCancel={() => setEditing(null)} />
  return (
    <>
      <ul className="devices">
        {list.map((a) => (
          <li key={a.id}>
            {editing === a.id ? form(a) : (
              <Entry title={a.name} text={a.instructions} note={a.model} confirm={t('assistants.confirm')} onEdit={() => setEditing(a.id)} onDelete={() => void attempt(async () => setList(await api.deleteAssistant(a.id)))} />
            )}
          </li>
        ))}
      </ul>
      {editing === 'new' ? form() : <button type="button" className="send" onClick={() => setEditing('new')}>{t('assistants.new')}</button>}
    </>
  )
}

export function Entry({ title, text, note, confirm, onEdit, onDelete }: { title: string; text: string; note?: string; confirm: string; onEdit: () => void; onDelete: () => void }) {
  const [asking, setAsking] = useState(false)
  return (
    <>
      <div className="row"><h3>{title}</h3>{note && <span>{note}</span>}</div>
      <p className="clamp">{text}</p>
      {asking ? (
        <div className="confirm">
          <p>{confirm}</p>
          <button type="button" className="stop" onClick={onDelete}>{t('models.delete')}</button>
          <button type="button" className="quiet" onClick={() => setAsking(false)}>{t('models.keep')}</button>
        </div>
      ) : (
        <div className="actions">
          <button type="button" className="quiet" onClick={onEdit}>{t('form.edit')}</button>
          <button type="button" className="quiet danger" onClick={() => setAsking(true)}>{t('models.delete')}</button>
        </div>
      )}
    </>
  )
}

function AssistantForm({ assistant: a, models, onSave, onCancel }: { assistant?: Assistant; models: Model[] | null; onSave: (a: Omit<Assistant, 'id'> & { id?: string }) => Promise<void>; onCancel: () => void }) {
  const [name, setName] = useState(a?.name ?? '')
  const [instructions, setInstructions] = useState(a?.instructions ?? '')
  const [model, setModel] = useState(a?.model ?? '')
  const submit = (e: FormEvent) => {
    e.preventDefault()
    void onSave({ id: a?.id, name, instructions, model })
  }
  return (
    <form className="fields" onSubmit={submit}>
      <label>{t('assistants.name')}<input value={name} maxLength={60} autoFocus onChange={(e) => setName(e.target.value)} /></label>
      <label>{t('assistants.instructions')}<textarea rows={6} value={instructions} maxLength={LIMIT} placeholder={t('assistants.hint')} onChange={(e) => setInstructions(e.target.value)} /></label>
      <label>
        {t('assistants.model')}
        <select value={model} onChange={(e) => setModel(e.target.value)}>
          <option value="">{t('assistants.anyModel')}</option>
          {models?.map((m) => <option key={m.name}>{m.name}</option>)}
          {model && !models?.some((m) => m.name === model) && <option>{model}</option>}
        </select>
      </label>
      <div className="buttons">
        <button type="submit" className="send" disabled={!name.trim() || !instructions.trim()}>{t('assistants.save')}</button>
        <button type="button" className="quiet" onClick={onCancel}>{t('models.keep')}</button>
      </div>
    </form>
  )
}

function Instructions({ attempt }: { attempt: Attempt }) {
  const [text, setText] = useState('')
  const [saved, setSaved] = useState(false)
  useEffect(() => void attempt(async () => setText(await api.instructions())), [attempt])
  return (
    <form className="fields" onSubmit={async (e) => { e.preventDefault(); setSaved(await attempt(() => api.setInstructions(text))) }}>
      <label>{t('instructions.label')}<textarea rows={4} value={text} maxLength={LIMIT} placeholder={t('instructions.hint')} onChange={(e) => { setText(e.target.value); setSaved(false) }} /></label>
      <div className="buttons">
        <button type="submit" className="send">{t('instructions.save')}</button>
        {saved && <span role="status">{t('form.saved')}</span>}
      </div>
    </form>
  )
}

function PromptList({ attempt }: { attempt: Attempt }) {
  const [list, setList] = useState<Prompt[]>([])
  const [editing, setEditing] = useState<string | null>(null)
  useEffect(() => void attempt(async () => setList(await api.prompts())), [attempt])
  const save = async (p: Omit<Prompt, 'id'> & { id?: string }) => {
    if (await attempt(async () => setList(await api.savePrompt(p)))) setEditing(null)
  }
  const form = (p?: Prompt) => <PromptForm key={p?.id ?? 'new'} prompt={p} onSave={save} onCancel={() => setEditing(null)} />
  return (
    <>
      <ul className="devices">
        {list.map((p) => (
          <li key={p.id}>
            {editing === p.id ? form(p) : (
              <Entry title={p.title} text={p.content} confirm={t('prompts.confirm')} onEdit={() => setEditing(p.id)} onDelete={() => void attempt(async () => setList(await api.deletePrompt(p.id)))} />
            )}
          </li>
        ))}
      </ul>
      {editing === 'new' ? form() : <button type="button" className="release" onClick={() => setEditing('new')}>{t('prompts.new')}</button>}
    </>
  )
}

function PromptForm({ prompt: p, onSave, onCancel }: { prompt?: Prompt; onSave: (p: Omit<Prompt, 'id'> & { id?: string }) => Promise<void>; onCancel: () => void }) {
  const [title, setTitle] = useState(p?.title ?? '')
  const [content, setContent] = useState(p?.content ?? '')
  return (
    <form className="fields" onSubmit={(e) => { e.preventDefault(); void onSave({ id: p?.id, title, content }) }}>
      <label>{t('prompts.name')}<input value={title} maxLength={60} autoFocus onChange={(e) => setTitle(e.target.value)} /></label>
      <label>{t('prompts.content')}<textarea rows={4} value={content} maxLength={LIMIT} onChange={(e) => setContent(e.target.value)} /></label>
      <div className="buttons">
        <button type="submit" className="send" disabled={!title.trim() || !content.trim()}>{t('prompts.save')}</button>
        <button type="button" className="quiet" onClick={onCancel}>{t('models.keep')}</button>
      </div>
    </form>
  )
}
