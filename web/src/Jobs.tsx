import { useCallback, useEffect, useState, useRef, type FormEvent } from 'react'
import { api, codeOf, type Job, type JobAction, type Model, type Schedule } from './api'
import { follow, navigate } from './hooks'
import { errorText, locale, t, textOr } from './i18n'

const minutes = (ms: number) => Math.round(ms / 60_000)

const reasonText = (job: Job) =>
  job.status === 'failed' ? errorText(job.reason ?? 'unknown') : job.reason ? t(`job.reason.${job.reason as 'time' | 'calls' | 'stopped'}`, { minutes: job.limitMinutes, calls: job.limitCalls }) : ''

/** Görevin planı, ilerlemesi ve kullanıcıdan beklediği karar. */
export function JobCard({ job, onChanged, onReport }: { job: Job; onChanged: () => void; onReport: (artifactId: string) => void }) {
  const [plan, setPlan] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  const decide = async (action: JobAction, steps?: string[]) => {
    setBusy(true)
    setFailure(null)
    try {
      await api.decideJob(job.id, action, steps)
      setPlan(null)
      onChanged()
    } catch (e) {
      setFailure(codeOf(e))
    } finally {
      setBusy(false)
    }
  }
  const button = (action: JobAction, label: string, main = false, steps?: string[]) => (
    <button type="button" className={main ? 'send' : 'quiet'} disabled={busy || steps?.length === 0} onClick={() => void decide(action, steps)}>{label}</button>
  )
  const asking = job.status === 'waiting_plan' || job.status === 'paused' || job.status === 'failed'
  const over = job.status === 'complete' || job.status === 'cancelled'
  const steps = plan?.split('\n').map((s) => s.trim()).filter(Boolean)
  return (
    <section className={asking ? 'job asking' : 'job'} aria-label={t('job.title')}>
      <h3 role="status">{t(`job.${job.status}`)}</h3>
      {job.dueAt && <p>{t('job.late', { due: moment.format(job.dueAt), started: moment.format(job.createdAt) })}</p>}
      {(job.status === 'paused' || job.status === 'failed') && <p>{reasonText(job)}</p>}
      {job.kind === 'research' && job.status === 'waiting_plan' && <p>{t('research.queries')}</p>}
      {plan !== null ? (
        <label>{t('job.planEdit')}<textarea rows={job.steps.length + 1} value={plan} onChange={(e) => setPlan(e.target.value)} /></label>
      ) : (
        <ol>
          {job.steps.map((s) => <li key={s.n} className={s.status}>{s.title} {s.status !== 'pending' && <em>{t(`job.step.${s.status}`)}</em>}</li>)}
        </ol>
      )}
      {job.steps.length > 0 && job.status !== 'waiting_plan' && <p className="help">{t(job.kind === 'research' ? 'research.spent' : 'job.spent', { minutes: minutes(job.spentMs), limitMinutes: job.limitMinutes, calls: job.calls, limitCalls: job.limitCalls })}</p>}
      {job.review && (job.review.checked === 0
        ? <p className="help">{t('job.noSources')}</p>
        : <>
            <p className="help">{t('job.review', { checked: job.review.checked, good: job.review.checked - job.review.weak.length })}</p>
            {job.review.weak.length > 0 && <ul className="weak">{job.review.weak.map((w) => <li key={w}>{w}</li>)}</ul>}
          </>)}
      {job.artifactId && <div className="buttons"><button type="button" className="send" onClick={() => onReport(job.artifactId!)}>{t('research.open')}</button></div>}
      {failure && <p className="note failed" role="alert">{errorText(failure)}</p>}
      {!over && (
        <div className="buttons">
          {job.status === 'waiting_plan' && button('approve', t('job.approve'), true, steps)}
          {job.status === 'waiting_plan' && plan === null && <button type="button" className="quiet" onClick={() => setPlan(job.steps.map((s) => s.title).join('\n'))}>{t('job.edit')}</button>}
          {(job.status === 'paused' || job.status === 'failed') && button('continue', t(job.status === 'failed' ? 'job.retry' : 'job.continue'), true)}
          {(job.status === 'paused' || job.status === 'failed') && job.steps.some((s) => s.status === 'done') && button('finish', t('job.finish'))}
          {button('cancel', t('job.cancel'))}
        </div>
      )}
    </section>
  )
}

type When = 'now' | Schedule['kind']

const week = [1, 2, 3, 4, 5, 6, 0] // pazartesiden
const dayName = (day: number, weekday: 'long' | 'short') => new Date(2024, 0, 7 + day).toLocaleDateString(locale, { weekday })
const moment = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' })
const clock = (minute: number) => `${String(Math.floor(minute / 60)).padStart(2, '0')}:${String(minute % 60).padStart(2, '0')}`
/** datetime-local alanının beklediği yerel saat. */
const localTime = (at: number) => { const d = new Date(at); return new Date(at - d.getTimezoneOffset() * 60_000).toISOString().slice(0, 16) }

function whenText(s: Schedule) {
  if (s.kind === 'folder') return t('schedule.onFile', { folder: s.folder ?? '' })
  if (s.kind === 'once') return s.nextAt ? moment.format(s.nextAt) : t('schedule.over')
  const days = week.filter((d) => ((s.weekdays ?? 0) >> d) & 1)
  return t('schedule.weekly', { days: days.length === 7 ? t('schedule.everyDay') : days.map((d) => dayName(d, 'long')).join(', '), time: clock(s.minute ?? 0) })
}

/** Görevleri listeler, yenisini başlatır ya da zamanlar. */
export function JobsPage({ local, models, model, onModel, version, onStarted }: { local: boolean; onStarted: () => Promise<void>; models: Model[] | null; model: string; onModel: (name: string) => void; version: number }) {
  const [jobs, setJobs] = useState<Job[]>([])
  const [schedules, setSchedules] = useState<Schedule[]>([])
  const [failure, setFailure] = useState<string | null>(null)
  const [goal, setGoal] = useState('')
  const [kind, setKind] = useState<'task' | 'research'>('task')
  const [askPlan, setAskPlan] = useState(true)
  const [allowWeb, setAllowWeb] = useState(false)
  const [limit, setLimit] = useState({ minutes: 30, calls: 30 })
  const [chosen, setWhen] = useState<When>('now')
  const research = kind === 'research'
  const when = research ? 'now' : chosen
  const [time, setTime] = useState('08:00')
  const [days, setDays] = useState(127)
  const [once, setOnce] = useState('')
  const [folder, setFolder] = useState('')
  const [editing, setEditing] = useState<{ id: string; model: string } | null>(null)
  const form = useRef<HTMLFormElement>(null)
  const used = editing?.model ?? model
  const load = useCallback(() => Promise.all([api.jobs(), api.schedules()]).then(([j, s]) => { setJobs(j); setSchedules(s) }, (e: unknown) => setFailure(codeOf(e))), [])
  useEffect(() => void load(), [load, version])
  const attempt = async (work: () => Promise<unknown>) => {
    setFailure(null)
    try {
      await work()
    } catch (e) {
      setFailure(codeOf(e))
    }
  }
  const edit = (s: Schedule) => {
    setEditing({ id: s.id, model: s.model })
    setKind('task')
    setGoal(s.goal)
    setWhen(s.kind)
    setLimit({ minutes: s.minutes, calls: s.calls })
    setAllowWeb(s.allowWeb)
    if (s.kind === 'weekly') { setTime(clock(s.minute ?? 0)); setDays(s.weekdays ?? 127) }
    setOnce(s.kind === 'once' && s.nextAt ? localTime(s.nextAt) : '')
    setFolder(s.folder ?? '')
    form.current?.querySelector('textarea')?.focus()
  }
  const reset = () => {
    setEditing(null)
    setGoal('')
    setWhen('now')
    setAllowWeb(false)
    setLimit({ minutes: 30, calls: 30 })
  }
  const start = (e: FormEvent) => {
    e.preventDefault()
    void attempt(async () => {
      if (when === 'now') {
        const job = await api.createJob({ kind, goal, model, askPlan: askPlan || research, allowWeb: allowWeb && !research, ...limit })
        void onStarted()
        navigate(`/chats/${job.chatId}`)
        return
      }
      const [hours = 0, mins = 0] = time.split(':').map(Number)
      const schedule = {
        kind: when, goal, model: used, ...limit, allowWeb: allowWeb && when !== 'folder',
        ...(when === 'weekly' && { minute: hours * 60 + mins, weekdays: days }),
        ...(when === 'once' && { nextAt: new Date(once).getTime() }),
        ...(when === 'folder' && { folder: folder.trim().replace(/^"(.*)"$/, '$1') }),
      }
      await (editing ? api.editSchedule(editing.id, schedule) : api.addSchedule(schedule))
      reset()
      await load()
    })
  }
  const number = (key: 'minutes' | 'calls', max: number) => (
    <label>{t(`job.${key}`)}<input type="number" min={1} max={max} value={limit[key]} onChange={(e) => setLimit({ ...limit, [key]: e.target.valueAsNumber || 1 })} /></label>
  )
  const tools = models?.find((m) => m.name === used)?.tools
  const timed = when === 'now' || (when === 'weekly' ? time && days : when === 'once' ? once : folder.trim())
  return (
    <main className="page">
      <div className="column">
        <h1>{t('jobs.title')}</h1>
        <p className="lead">{t('jobs.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        <form className="fields" ref={form} aria-label={editing ? t('schedule.editing') : undefined} onSubmit={start}>
          {editing && <h2>{t('schedule.editing')}</h2>}
          {!editing && <label>{t('job.kind')}
            <select value={kind} onChange={(e) => setKind(e.target.value as typeof kind)}>
              <option value="task">{t('job.kind.task')}</option>
              <option value="research">{t('job.kind.research')}</option>
            </select>
          </label>}
          {research && <p className="help">{t('research.help')}</p>}
          <label>{t(research ? 'research.question' : 'job.goal')}<textarea rows={4} maxLength={4000} value={goal} onChange={(e) => setGoal(e.target.value)} /></label>
          {!research && <label>{t('schedule.when')}
            <select value={when} onChange={(e) => setWhen(e.target.value as When)}>
              {(['now', 'once', 'weekly', 'folder'] as const).filter((w) => (local || w !== 'folder') && !(editing && w === 'now')).map((w) => <option key={w} value={w}>{t(`schedule.kind.${w}`)}</option>)}
            </select>
          </label>}
          {when === 'once' && <label>{t('schedule.at')}<input type="datetime-local" value={once} onChange={(e) => setOnce(e.target.value)} /></label>}
          {when === 'weekly' && (
            <>
              <label>{t('schedule.time')}<input type="time" value={time} onChange={(e) => setTime(e.target.value)} /></label>
              <fieldset className="days">
                <legend>{t('schedule.days')}</legend>
                {week.map((d) => <label key={d} className="toggle"><input type="checkbox" aria-label={dayName(d, 'long')} checked={((days >> d) & 1) === 1} onChange={() => setDays(days ^ (1 << d))} />{dayName(d, 'short')}</label>)}
              </fieldset>
            </>
          )}
          {when === 'folder' && <label>{t('schedule.folder')}<input value={folder} placeholder={t('knowledge.folderHint')} onChange={(e) => setFolder(e.target.value)} /></label>}
          {when !== 'now' && <p className="help">{t(when === 'folder' ? 'schedule.folderHelp' : 'schedule.help')}</p>}
          <label>{t('composer.model')}
            <select value={used} onChange={(e) => editing ? setEditing({ ...editing, model: e.target.value }) : onModel(e.target.value)}>
              {editing && models && !models.some((m) => m.name === used) && <option>{used}</option>}
              {models?.map((m) => <option key={m.name}>{m.name}</option>)}
            </select>
          </label>
          {models && !tools && !research && <p className="help">{t('job.noTools')}</p>}
          {number('minutes', 600)}
          {!research && number('calls', 500)}
          {when === 'now' && !research && <label className="check"><input type="checkbox" checked={askPlan} onChange={(e) => setAskPlan(e.target.checked)} />{t('job.askPlan')}</label>}
          {when !== 'folder' && !research && <label className="check"><input type="checkbox" checked={allowWeb} onChange={(e) => setAllowWeb(e.target.checked)} />{t('job.allowWeb')}</label>}
          <div className="buttons"><button type="submit" className="send" disabled={!goal.trim() || !used || !timed}>{t(editing ? 'form.save' : research ? 'research.start' : when === 'now' ? 'job.start' : 'schedule.save')}</button>{editing && <button type="button" className="quiet" onClick={reset}>{t('models.keep')}</button>}</div>
        </form>
        {schedules.length > 0 && (
          <>
            <h2>{t('schedule.list')}</h2>
            <ul className="devices">
              {schedules.map((s) => (
                <li key={s.id}>
                  <strong>{s.goal}</strong>
                  <p className="help">{whenText(s)}{s.enabled && s.kind === 'weekly' && s.nextAt && ` ${t('schedule.next', { at: moment.format(s.nextAt) })}`}</p>
                  {s.note && <p className="note failed">{s.note === 'busy' ? t('schedule.busy') : errorText(s.note)}</p>}
                  <div className="buttons">
                    {(s.enabled || s.kind !== 'once') && <label className="toggle"><input type="checkbox" checked={s.enabled} onChange={(e) => { const on = e.target.checked; void attempt(async () => { await api.enableSchedule(s.id, on); await load() }) }} />{t('schedule.enabled')}</label>}
                    {s.lastChatId && <a href={`/chats/${s.lastChatId}`} onClick={follow}>{t('schedule.last')}</a>}
                    {(local || s.kind !== 'folder') && <button type="button" className="quiet" onClick={() => edit(s)}>{t('form.edit')}</button>}
                    <button type="button" className="quiet" onClick={() => void attempt(async () => { await api.deleteSchedule(s.id); if (editing?.id === s.id) reset(); await load() })}>{t('schedule.delete')}</button>
                  </div>
                </li>
              ))}
            </ul>
          </>
        )}
        <h2>{t('jobs.list')}</h2>
        {jobs.length === 0 && <p className="help">{t('jobs.empty')}</p>}
        <ul className="devices">
          {jobs.map((j) => (
            <li key={j.id}>
              <a href={`/chats/${j.chatId}`} onClick={follow}>{j.goal}</a>
              <p className="help">{textOr(`job.${j.status}`, j.status)} {j.steps.length > 0 && t('job.progress', { done: j.steps.filter((s) => s.status === 'done').length, total: j.steps.length })} {moment.format(j.createdAt)}</p>
            </li>
          ))}
        </ul>
      </div>
    </main>
  )
}
