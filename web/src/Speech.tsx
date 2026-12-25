import { useCallback, useEffect, useState } from 'react'
import { api, codeOf, type HelperId, type Speech } from './api'
import { HelperList, useHelpers } from './Helpers'
import { errorText, locale, t } from './i18n'
import { VoiceSettings } from './Voice'
import { clock, useRecorder } from './useRecorder'

const percent = (n: number) => t('speech.percent', { n: (100 * n).toLocaleString(locale, { maximumFractionDigits: 1 }) })

export function SpeechPage() {
  const [speech, setSpeech] = useState<Speech | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const load = useCallback(() => void api.speech().then(setSpeech, (e) => setFailure(codeOf(e))), [])
  useEffect(load, [load])
  const [changes, setChanges] = useState(0)
  const changed = useCallback(() => { load(); setChanges((n) => n + 1) }, [load])
  const helpers = useHelpers(changed)
  const attempt = async (action: () => Promise<unknown>) => {
    setFailure(null)
    try {
      await action()
    } catch (e) {
      setFailure(codeOf(e))
    }
  }
  return (
    <main className="page">
      <div className="column">
        <h1>{t('speech.title')}</h1>
        <p className="lead">{t('speech.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        {speech && (
          <>
            <section>
              <h2>{t('speech.dictation')}</h2>
              <p role="status">{t(speech.ready ? 'speech.on' : 'speech.off')}</p>
              <HelperList kinds={['speech-program', 'speech-model']} state={helpers} chosen={speech.model} onChoose={(id) => attempt(async () => setSpeech(await api.setSpeech(id)))} onChanged={load} />
            </section>
            <VoiceSettings helpers={helpers} changes={changes} />
            <Measure speech={speech} onSpeech={setSpeech} attempt={attempt} installed={helpers.helpers?.items.filter((i) => i.kind === 'speech-model' && i.installed).map((i) => i.id) ?? []} />
          </>
        )}
      </div>
    </main>
  )
}

function Measure({ speech, onSpeech, attempt, installed }: { speech: Speech; onSpeech: (s: Speech) => void; attempt: (action: () => Promise<unknown>) => Promise<void>; installed: HelperId[] }) {
  const { seconds, start, stop, cancel } = useRecorder()
  const [sentence, setSentence] = useState<number | null>(null)
  const [measuring, setMeasuring] = useState<HelperId | null>(null)
  const recorded = speech.sentences.filter((s) => s.recorded).length
  const measure = () =>
    attempt(async () => {
      try {
        for (const id of installed) {
          setMeasuring(id)
          onSpeech(await api.measureSpeech(id))
        }
      } finally {
        setMeasuring(null)
      }
    })
  return (
    <section>
      <h2>{t('speech.measure')}</h2>
      <p className="help">{t('speech.measureHelp')}</p>
      <ol className="sentences">
        {speech.sentences.map((s, n) => (
          <li key={s.text}>
            <p>{s.text}</p>
            <div className="actions">
              {sentence === n && seconds !== null ? (
                <>
                  <span role="status">{t('speech.listening', { time: clock(seconds) })}</span>
                  <button type="button" className="quiet" onClick={() => attempt(async () => onSpeech(await api.recordSentence(n, await stop())))}>{t('speech.save')}</button>
                  <button type="button" className="quiet" onClick={cancel}>{t('speech.cancel')}</button>
                </>
              ) : (
                <button type="button" className="quiet" disabled={seconds !== null || measuring !== null} aria-label={t(s.recorded ? 'speech.recordAgainN' : 'speech.recordN', { n: String(n + 1) })} onClick={() => attempt(async () => { await start(); setSentence(n) })}>
                  {t(s.recorded ? 'speech.recordAgain' : 'speech.record')}
                </button>
              )}
              {s.recorded && <span className="fit">{t('speech.recorded')}</span>}
            </div>
          </li>
        ))}
      </ol>
      <button type="button" className="send" disabled={!speech.ready || !recorded || measuring !== null || seconds !== null} onClick={() => void measure()}>{t('speech.start')}</button>
      {measuring && <p role="status">{t('speech.measuring', { name: t(`helper.${measuring}`) })}</p>}
      {speech.results.length > 0 && (
        <table className="results">
          <thead><tr><th>{t('speech.model')}</th><th>{t('speech.errors')}</th><th>{t('speech.speed')}</th></tr></thead>
          <tbody>
            {speech.results.toSorted((a, b) => a.errorRate - b.errorRate).map((r) => (
              <tr key={r.model}>
                <td>
                  <details>
                    <summary>{t(`helper.${r.model}`)}</summary>
                    <ul>{r.heard.map((h) => <li key={h.sentence}>{h.text || t('speech.silent')}</li>)}</ul>
                  </details>
                </td>
                <td>{percent(r.errorRate)}</td>
                <td>{t('speech.seconds', { audio: r.audioSeconds.toFixed(0), took: r.seconds.toLocaleString(locale, { maximumFractionDigits: 1 }) })}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  )
}
