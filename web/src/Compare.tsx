import { useCallback, useEffect, useState } from 'react'
import { api, codeOf, type EvalAnswer, type Evals, type Model, type Score } from './api'
import { errorText, t } from './i18n'
import { Markdown } from './Markdown'

const speed = (tokens: number, ms: number) => (ms > 0 && tokens > 0 ? t('compare.speed', { n: String(Math.round((tokens * 1000) / ms)) }) : '')

export function ComparePage({ models, problem }: { models: Model[] | null; problem: string | null }) {
  const [state, setState] = useState<Evals | null>(null)
  const [prompt, setPrompt] = useState('')
  const [picked, setPicked] = useState<[string, string]>(['', ''])
  const [failure, setFailure] = useState<string | null>(null)
  const names = models?.map((m) => m.name) ?? []
  const first = names.includes(picked[0]) ? picked[0] : (names[0] ?? '')
  const second = names.includes(picked[1]) ? picked[1] : (names[1] ?? names[0] ?? '')
  const job = state?.job ?? null
  const running = job?.running ?? false

  const run = useCallback(async (action: () => Promise<Evals>) => {
    try {
      setState(await action())
      setFailure(null)
    } catch (e) {
      setFailure(codeOf(e))
    }
  }, [])
  useEffect(() => {
    void run(api.evals)
    if (!running) return
    const timer = setInterval(() => void run(api.evals), 1000)
    return () => clearInterval(timer)
  }, [run, running])

  const canStart = !running && problem === null && names.length > 0
  const warning = problem ?? failure
  const done = job?.answers.filter((a) => a.done).length ?? 0

  const capable = models?.filter((m) => m.tools).map((m) => m.name) ?? []
  const results = job?.models.map((m) => <ExamAnswers key={m} model={m} answers={job.answers.filter((a) => a.model === m && a.done)} />)
  return (
    <main className="page">
      <div className="column wide">
        <h1>{t('compare.title')}</h1>
        {warning && <p className="warning" role="alert">{errorText(warning)}</p>}
        <form className="ask" onSubmit={(e) => { e.preventDefault(); void run(() => api.startEval([first, second], prompt)) }}>
          <textarea aria-label={t('compare.prompt')} placeholder={t('compare.prompt')} rows={3} value={prompt} onChange={(e) => setPrompt(e.target.value)} />
          <div className="pick">
            {[first, second].map((value, i) => (
              <select key={i} aria-label={t(i ? 'compare.second' : 'compare.first')} value={value} onChange={(e) => setPicked(i ? [first, e.target.value] : [e.target.value, second])}>
                {names.map((n) => <option key={n}>{n}</option>)}
              </select>
            ))}
            <button type="submit" className="send" disabled={!canStart || !prompt.trim() || first === second}>{t('compare.start')}</button>
          </div>
        </form>
        {running && (
          <p className="running" role="status">
            {t('compare.progress', { done: String(done), total: String(job!.answers.length) })}
            <button type="button" className="quiet" onClick={() => void run(api.cancelEval)}>{t('compare.stop')}</button>
          </p>
        )}
        {job?.cancelled && <p className="lead">{t('compare.cancelled')}</p>}
        {job?.kind === 'compare' && (
          <div className="pair">
            {job.answers.map((a) => (
              <section key={a.model}>
                <h3>{a.model}</h3>
                <p className="help">{a.done ? speed(a.outputTokens, a.durationMs) : t('compare.waiting')}</p>
                {a.errorCode ? <p className="note failed">{errorText(a.errorCode)}</p> : <Markdown text={a.text} />}
              </section>
            ))}
          </div>
        )}
        <h2>{t('exam.title')}</h2>
        <p className="lead">{t('exam.body')}</p>
        {state && <Scores scores={state.scores} />}
        <button type="button" className="release" disabled={!canStart} onClick={() => void run(() => api.startEval(names))}>{t('exam.start')}</button>
        {job?.kind === 'exam' && results}
        <h2>{t('toolExam.title')}</h2>
        <p className="lead">{t('toolExam.body')}</p>
        {state && <Scores scores={state.toolScores} />}
        <button type="button" className="release" disabled={!canStart || !capable.length} onClick={() => void run(() => api.startEval(capable, undefined, true))}>{t('toolExam.start')}</button>
        {job?.kind === 'tools' && results}
      </div>
    </main>
  )
}

function Scores({ scores }: { scores: Score[] }) {
  if (!scores.length) return null
  return (
    <div className="table">
      <table>
        <thead><tr><th>{t('composer.model')}</th><th>{t('exam.score')}</th><th>{t('exam.speed')}</th></tr></thead>
        <tbody>
          {scores.map((s) => (
            <tr key={s.model}><td>{s.model}</td><td>{`${s.passed} / ${s.total}`}</td><td>{speed(s.outputTokens, s.durationMs)}</td></tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

function ExamAnswers({ model, answers }: { model: string; answers: EvalAnswer[] }) {
  if (!answers.length) return null
  return (
    <>
      <h3 className="exam-model">{model}</h3>
      <ul className="exam">
        {answers.map((a) => (
          <li key={a.questionId}>
            <span className={a.passed ? 'fit gpu' : 'fit tooBig'}>{t(a.passed ? 'exam.right' : 'exam.wrong')}</span>
            <div>
              <strong>{a.topic}</strong>
              <p>{a.prompt}</p>
              <p className="given">{a.errorCode ? errorText(a.errorCode) : a.text}</p>
            </div>
          </li>
        ))}
      </ul>
    </>
  )
}
