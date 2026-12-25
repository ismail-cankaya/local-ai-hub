import { useEffect, useState, type FormEvent } from 'react'
import { api, codeOf, type Model, type Person } from './api'
import { follow } from './hooks'
import { errorText, locale, t } from './i18n'

const day = new Intl.DateTimeFormat(locale, { dateStyle: 'medium' })
const DAY = 86_400_000

/** Asistanı kullanan kişiler; yalnızca bilgisayarın ekranında açılır. */
export function UsersPage({ models }: { models: Model[] | null }) {
  const [people, setPeople] = useState<Person[] | null>(null)
  const [editing, setEditing] = useState<Person | 'new' | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const attempt = async (work: () => Promise<Person[]>) => {
    setFailure(null)
    try {
      setPeople(await work())
      return true
    } catch (e) {
      setFailure(codeOf(e))
      return false
    }
  }
  useEffect(() => void attempt(api.users), [])
  const others = people?.filter((p) => p.role !== 'owner') ?? []
  return (
    <main className="page">
      <div className="column">
        <h1>{t('users.title')}</h1>
        <p className="lead">{t('users.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        {people && others.length === 0 && <p>{t('users.none')}</p>}
        {others.length > 0 && (
          <ul className="devices">
            {others.map((p) => <Row key={p.id} person={p} onEdit={() => setEditing(p)} onClose={() => void attempt(() => api.closeUser(p.id))} onDelete={() => void attempt(() => api.deleteUser(p.id))} />)}
          </ul>
        )}
        {editing ? (
          <PersonForm key={editing === 'new' ? 'new' : editing.id} person={editing === 'new' ? null : editing} models={models ?? []} onCancel={() => setEditing(null)}
            onSave={async (p) => { if (await attempt(() => api.saveUser(p))) setEditing(null) }} />
        ) : <div className="buttons"><button type="button" className="send" onClick={() => setEditing('new')}>{t('users.add')}</button></div>}
        <p className="help">{t('users.pairHelp')} <a href="/devices" onClick={follow}>{t('nav.devices')}</a></p>
      </div>
    </main>
  )
}

function Row({ person: p, onEdit, onClose, onDelete }: { person: Person; onEdit: () => void; onClose: () => void; onDelete: () => void }) {
  const [asking, setAsking] = useState(false)
  const closed = p.expiresAt !== 0 && p.expiresAt <= Date.now()
  return (
    <li>
      <div className="row"><h3>{p.name}</h3><span>{t(`users.${p.role}`)}</span></div>
      <p className="help">
        {[
          closed ? t('users.closed') : p.expiresAt ? t('users.until', { date: day.format(p.expiresAt) }) : '',
          p.dailyLimit ? t('users.usedOf', { used: p.usedToday, limit: p.dailyLimit }) : t('users.used', { used: p.usedToday }),
          p.models.length ? t('users.only', { models: p.models.join(', ') }) : '',
        ].filter(Boolean).join(' ')}
      </p>
      {asking ? (
        <div className="confirm">
          <p>{t('users.deleteConfirm', { name: p.name })}</p>
          <button type="button" className="stop" onClick={onDelete}>{t('users.deleteNow')}</button>
          <button type="button" className="quiet" onClick={() => setAsking(false)}>{t('models.keep')}</button>
        </div>
      ) : (
        <div className="actions">
          <button type="button" className="quiet" onClick={onEdit}>{t('users.edit')}</button>
          {!closed && <button type="button" className="quiet" onClick={onClose}>{t('users.close')}</button>}
          <button type="button" className="quiet danger" onClick={() => setAsking(true)}>{t('users.delete')}</button>
        </div>
      )}
    </li>
  )
}

function PersonForm({ person, models, onSave, onCancel }: { person: Person | null; models: Model[]; onSave: (p: Parameters<typeof api.saveUser>[0]) => Promise<void>; onCancel: () => void }) {
  const [name, setName] = useState(person?.name ?? '')
  const [role, setRole] = useState<'member' | 'guest'>(person?.role === 'guest' ? 'guest' : 'member')
  const [limit, setLimit] = useState(String(person?.dailyLimit ?? 0))
  const left = person?.expiresAt ? Math.max(1, Math.ceil((person.expiresAt - Date.now()) / DAY)) : 0
  const [days, setDays] = useState(String(left))
  const [only, setOnly] = useState<string[]>(person?.models ?? [])
  const length = Number(days)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    // Süre yalnızca değiştirildiyse gönderilir; yoksa her kaydetme onu uzatırdı.
    void onSave({ ...(person && { id: person.id }), name: name.trim(), role, dailyLimit: Number(limit), models: only, ...((!person || length !== left) && { days: length }) })
  }
  return (
    <form className="fields" onSubmit={submit}>
      <h2>{person ? person.name : t('users.add')}</h2>
      <label>{t('users.name')}<input value={name} maxLength={60} autoFocus onChange={(e) => setName(e.target.value)} /></label>
      <label>{t('users.role')}
        <select value={role} onChange={(e) => { const next = e.target.value as typeof role; setRole(next); if (next === 'guest' && length === 0) setDays('1') }}>
          <option value="member">{t('users.member')}</option>
          <option value="guest">{t('users.guest')}</option>
        </select>
      </label>
      <p className="help">{t(role === 'guest' ? 'users.guestHelp' : 'users.memberHelp')}</p>
      <label>{t(role === 'guest' ? 'users.days' : 'users.daysOptional')}<input type="number" min={role === 'guest' ? 1 : 0} max={365} value={days} onChange={(e) => setDays(e.target.value)} /></label>
      <label>{t('users.limit')}<input type="number" min={0} value={limit} onChange={(e) => setLimit(e.target.value)} /></label>
      {models.length > 0 && (
        <fieldset>
          <legend>{t('users.models')}</legend>
          {models.map((m) => <label key={m.name} className="check"><input type="checkbox" checked={only.includes(m.name)} onChange={(e) => setOnly(e.target.checked ? [...only, m.name] : only.filter((x) => x !== m.name))} />{m.name}</label>)}
        </fieldset>
      )}
      <div className="buttons">
        <button type="submit" className="send" disabled={!name.trim()}>{t('form.save')}</button>
        <button type="button" className="quiet" onClick={onCancel}>{t('models.keep')}</button>
      </div>
    </form>
  )
}
