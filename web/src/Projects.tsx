import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, codeOf, type Chat, type Collection, type Model, type Project } from './api'
import { follow, navigate } from './hooks'
import { errorText, t } from './i18n'
import { Pool } from './Knowledge'
import { templates } from './templates'

const LIMIT = 2000

export function ProjectsPage({ projects, local, models, onChanged }: { projects: Project[]; local: boolean; models: Model[] | null; onChanged: () => Promise<void> }) {
  const [adding, setAdding] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  const save = async (p: Omit<Project, 'id' | 'collectionId'>, folder: string) => {
    setFailure(null)
    try {
      const saved = await api.saveProject({ ...p, ...(folder && { folder }) })
      await onChanged()
      navigate(`/projects/${saved.id}`)
    } catch (e) {
      setFailure(codeOf(e))
    }
  }
  return (
    <main className="page">
      <div className="column">
        <h1>{t('projects.title')}</h1>
        <p className="lead">{t('projects.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        <ul className="devices">
          {projects.map((p) => (
            <li key={p.id}>
              <h3><a href={`/projects/${p.id}`} onClick={follow}>{p.name}</a></h3>
              {p.instructions && <p className="clamp">{p.instructions}</p>}
            </li>
          ))}
        </ul>
        {adding ? <ProjectForm local={local} models={models} onSave={save} onCancel={() => setAdding(false)} /> : <button type="button" className="send" onClick={() => setAdding(true)}>{t('projects.new')}</button>}
      </div>
    </main>
  )
}

function ProjectForm({ project: p, local, models, onSave, onCancel }: { project?: Project; local: boolean; models: Model[] | null; onSave: (p: Omit<Project, 'id' | 'collectionId'>, folder: string) => Promise<void>; onCancel: () => void }) {
  const [name, setName] = useState(p?.name ?? '')
  const [instructions, setInstructions] = useState(p?.instructions ?? '')
  const [model, setModel] = useState(p?.model ?? '')
  const [folder, setFolder] = useState('')
  const submit = (e: FormEvent) => {
    e.preventDefault()
    void onSave({ name: name.trim(), instructions: instructions.trim(), model }, folder.trim().replace(/^"(.*)"$/, '$1'))
  }
  return (
    <form className="fields" onSubmit={submit}>
      <label>{t('projects.name')}<input value={name} maxLength={60} autoFocus onChange={(e) => setName(e.target.value)} /></label>
      {!p && (
        <label>
          {t('projects.template')}
          <select defaultValue="" onChange={(e) => { const chosen = templates.find((x) => x.id === e.target.value); setInstructions(chosen ? t(chosen.instructions) : '') }}>
            <option value="">{t('projects.blank')}</option>
            {templates.map((x) => <option key={x.id} value={x.id}>{t(x.name)}</option>)}
          </select>
        </label>
      )}
      <label>{t('projects.instructions')}<textarea rows={6} maxLength={LIMIT} value={instructions} onChange={(e) => setInstructions(e.target.value)} /></label>
      <label>
        {t('assistants.model')}
        <select value={model} onChange={(e) => setModel(e.target.value)}>
          <option value="">{t('assistants.anyModel')}</option>
          {models?.map((m) => <option key={m.name}>{m.name}</option>)}
          {model && !models?.some((m) => m.name === model) && <option>{model}</option>}
        </select>
      </label>
      {!p && local && <label>{t('knowledge.folder')}<input value={folder} placeholder={t('knowledge.folderHint')} onChange={(e) => setFolder(e.target.value)} /></label>}
      <div className="buttons">
        <button type="submit" className="send" disabled={!name.trim()}>{t('projects.save')}</button>
        <button type="button" className="quiet" onClick={onCancel}>{t('models.keep')}</button>
      </div>
    </form>
  )
}

export function ProjectPage({ project: p, chats, local, models, installed, onStart, onChanged }: {
  project: Project
  chats: Chat[]
  local: boolean
  models: Model[] | null
  installed: Model[] | null
  onStart: () => void
  onChanged: () => Promise<void>
}) {
  const [mode, setMode] = useState<'view' | 'edit' | 'delete'>('view')
  const [pool, setPool] = useState<Collection | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const refresh = useCallback(async () => setPool((await api.collection(p.collectionId)).collection), [p.collectionId])
  const attempt = useCallback(async (action: () => Promise<unknown>) => {
    setFailure(null)
    try {
      await action()
      return true
    } catch (e) {
      setFailure(codeOf(e))
      return false
    }
  }, [])
  useEffect(() => {
    void attempt(refresh)
    const timer = setInterval(() => void refresh().catch(() => undefined), 5000)
    return () => clearInterval(timer)
  }, [attempt, refresh])
  const own = chats.filter((c) => c.projectId === p.id)
  return (
    <main className="page">
      <div className="column">
        <h1>{p.name}</h1>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        {mode === 'edit' ? (
          <ProjectForm project={p} local={local} models={models} onCancel={() => setMode('view')} onSave={async (next) => { if (await attempt(async () => { await api.saveProject({ ...next, id: p.id }); await onChanged() })) setMode('view') }} />
        ) : (
          <>
            <p className="lead instructions">{p.instructions || t('projects.noInstructions')}</p>
            <button type="button" className="send" onClick={onStart}>{t('projects.start')}</button>
            {mode === 'delete' ? (
              <div className="confirm">
                <p>{t('projects.confirm')}</p>
                <button type="button" className="stop" onClick={() => void attempt(async () => { await api.deleteProject(p.id); await onChanged(); navigate('/projects') })}>{t('models.delete')}</button>
                <button type="button" className="quiet" onClick={() => setMode('view')}>{t('models.keep')}</button>
              </div>
            ) : (
              <div className="actions">
                <button type="button" className="quiet" onClick={() => setMode('edit')}>{t('projects.edit')}</button>
                <button type="button" className="quiet danger" onClick={() => setMode('delete')}>{t('projects.delete')}</button>
              </div>
            )}
          </>
        )}
        <h2>{t('projects.files')}</h2>
        <p className="help">{t('projects.filesLead')}</p>
        {pool && <Pool pool={pool} canEmbed={installed?.some((m) => m.embedding) ?? false} attempt={async (action) => attempt(async () => { await action(); await refresh() })} />}
        <h2>{t('nav.chats')}</h2>
        {own.length === 0 && <p className="help">{t('projects.noChats')}</p>}
        <ul className="devices">
          {own.map((c) => <li key={c.id}><a href={`/chats/${c.id}`} onClick={follow}>{c.title}</a></li>)}
        </ul>
      </div>
    </main>
  )
}
