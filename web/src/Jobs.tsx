import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, codeOf, type Job, type JobAction, type Model } from './api'
import { follow, navigate } from './hooks'
import { errorText, t, textOr } from './i18n'

const minutes = (ms: number) => Math.round(ms / 60_000)

const reasonText = (job: Job) =>
  job.status === 'failed' ? errorText(job.reason ?? 'unknown') : job.reason ? t(`job.reason.${job.reason as 'time' | 'calls' | 'stopped'}`, { minutes: job.limitMinutes, calls: job.limitCalls }) : ''

/** Görevin planı, ilerlemesi ve kullanıcıdan beklediği karar. */
export function JobCard({ job, onChanged }: { job: Job; onChanged: () => void }) {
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
      {(job.status === 'paused' || job.status === 'failed') && <p>{reasonText(job)}</p>}
      {plan !== null ? (
        <label>{t('job.planEdit')}<textarea rows={job.steps.length + 1} value={plan} onChange={(e) => setPlan(e.target.value)} /></label>
      ) : (
        <ol>
          {job.steps.map((s) => <li key={s.n} className={s.status}>{s.title} {s.status !== 'pending' && <em>{t(`job.step.${s.status}`)}</em>}</li>)}
        </ol>
      )}
      {job.steps.length > 0 && job.status !== 'waiting_plan' && <p className="help">{t('job.spent', { minutes: minutes(job.spentMs), limitMinutes: job.limitMinutes, calls: job.calls, limitCalls: job.limitCalls })}</p>}
      {job.review && (job.review.checked === 0
        ? <p className="help">{t('job.noSources')}</p>
        : <>
            <p className="help">{t('job.review', { checked: job.review.checked, good: job.review.checked - job.review.weak.length })}</p>
            {job.review.weak.length > 0 && <ul className="weak">{job.review.weak.map((w) => <li key={w}>{w}</li>)}</ul>}
          </>)}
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

/** Görevleri listeler ve yenisini başlatır. */
export function JobsPage({ models, model, onModel, version, onStarted }: { onStarted: () => Promise<void>; models: Model[] | null; model: string; onModel: (name: string) => void; version: number }) {
  const [jobs, setJobs] = useState<Job[]>([])
  const [failure, setFailure] = useState<string | null>(null)
  const [goal, setGoal] = useState('')
  const [askPlan, setAskPlan] = useState(true)
  const [limit, setLimit] = useState({ minutes: 30, calls: 30 })
  const load = useCallback(() => api.jobs().then(setJobs, (e: unknown) => setFailure(codeOf(e))), [])
  useEffect(() => void load(), [load, version])
  const start = async (e: FormEvent) => {
    e.preventDefault()
    setFailure(null)
    try {
      const job = await api.createJob({ goal, model, askPlan, ...limit })
      void onStarted()
      navigate(`/chats/${job.chatId}`)
    } catch (x) {
      setFailure(codeOf(x))
    }
  }
  const number = (key: 'minutes' | 'calls', max: number) => (
    <label>{t(`job.${key}`)}<input type="number" min={1} max={max} value={limit[key]} onChange={(e) => setLimit({ ...limit, [key]: e.target.valueAsNumber || 1 })} /></label>
  )
  const tools = models?.find((m) => m.name === model)?.tools
  return (
    <main className="page">
      <div className="column">
        <h1>{t('jobs.title')}</h1>
        <p className="lead">{t('jobs.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        <form className="fields" onSubmit={(e) => void start(e)}>
          <label>{t('job.goal')}<textarea rows={4} maxLength={4000} value={goal} onChange={(e) => setGoal(e.target.value)} /></label>
          <label>{t('composer.model')}
            <select value={model} onChange={(e) => onModel(e.target.value)}>{models?.map((m) => <option key={m.name}>{m.name}</option>)}</select>
          </label>
          {models && !tools && <p className="help">{t('job.noTools')}</p>}
          {number('minutes', 600)}
          {number('calls', 500)}
          <label className="check"><input type="checkbox" checked={askPlan} onChange={(e) => setAskPlan(e.target.checked)} />{t('job.askPlan')}</label>
          <div className="buttons"><button type="submit" className="send" disabled={!goal.trim() || !model}>{t('job.start')}</button></div>
        </form>
        <h2>{t('jobs.list')}</h2>
        {jobs.length === 0 && <p className="help">{t('jobs.empty')}</p>}
        <ul className="devices">
          {jobs.map((j) => (
            <li key={j.id}>
              <a href={`/chats/${j.chatId}`} onClick={follow}>{j.goal}</a>
              <p className="help">{textOr(`job.${j.status}`, j.status)} {j.steps.length > 0 && t('job.progress', { done: j.steps.filter((s) => s.status === 'done').length, total: j.steps.length })} {new Date(j.createdAt).toLocaleString('tr')}</p>
            </li>
          ))}
        </ul>
      </div>
    </main>
  )
}
