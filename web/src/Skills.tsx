import { useEffect, useState } from 'react'
import { api, type Skill } from './api'
import { Entry, LIMIT, type Attempt } from './Assistants'
import { t } from './i18n'

type Draft = Omit<Skill, 'id'> & { id?: string }

/** Tekrar kullanılan iş tarifleri (ADR-0037). */
export function SkillList({ attempt }: { attempt: Attempt }) {
  const [list, setList] = useState<Skill[]>([])
  const [editing, setEditing] = useState<string | null>(null)
  useEffect(() => void attempt(async () => setList(await api.skills())), [attempt])
  const save = async (s: Draft) => {
    if (await attempt(async () => setList(await api.saveSkill(s)))) setEditing(null)
  }
  const form = (s?: Skill) => <SkillForm key={s?.id ?? 'new'} skill={s} onSave={save} onCancel={() => setEditing(null)} />
  return (
    <>
      <ul className="devices">
        {list.map((s) => (
          <li key={s.id}>
            {editing === s.id ? form(s) : (
              <Entry title={s.name} text={s.description} note={s.auto ? t('skills.autoNote') : undefined} confirm={t('skills.confirm')} onEdit={() => setEditing(s.id)} onDelete={() => void attempt(async () => setList(await api.deleteSkill(s.id)))} />
            )}
          </li>
        ))}
      </ul>
      {editing === 'new' ? form() : <button type="button" className="release" onClick={() => setEditing('new')}>{t('skills.new')}</button>}
    </>
  )
}

function SkillForm({ skill, onSave, onCancel }: { skill?: Skill; onSave: (s: Draft) => Promise<void>; onCancel: () => void }) {
  const [draft, setDraft] = useState<Draft>(skill ?? { name: '', description: '', steps: '', auto: false })
  const set = (patch: Partial<Draft>) => setDraft({ ...draft, ...patch })
  return (
    <form className="fields" onSubmit={(e) => { e.preventDefault(); void onSave(draft) }}>
      <label>{t('skills.name')}<input value={draft.name} maxLength={60} autoFocus onChange={(e) => set({ name: e.target.value })} /></label>
      <label>{t('skills.description')}<input value={draft.description} maxLength={200} placeholder={t('skills.descriptionHint')} onChange={(e) => set({ description: e.target.value })} /></label>
      <label>{t('skills.steps')}<textarea rows={6} value={draft.steps} maxLength={LIMIT} placeholder={t('skills.stepsHint')} onChange={(e) => set({ steps: e.target.value })} /></label>
      <label className="check"><input type="checkbox" checked={draft.auto} onChange={(e) => set({ auto: e.target.checked })} />{t('skills.auto')}</label>
      <div className="buttons">
        <button type="submit" className="send" disabled={!draft.name.trim() || !draft.description.trim() || !draft.steps.trim()}>{t('skills.save')}</button>
        <button type="button" className="quiet" onClick={onCancel}>{t('models.keep')}</button>
      </div>
    </form>
  )
}
