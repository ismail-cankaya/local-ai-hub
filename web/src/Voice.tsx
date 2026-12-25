import { useCallback, useEffect, useState } from 'react'
import { api, codeOf, type HelperId, type Voice } from './api'
import { HelperList, type useHelpers } from './Helpers'
import { errorText, locale, t } from './i18n'
import { playAll, stopSpeaking, useSpeaking } from './speaker'

const speeds = [0.8, 1, 1.2, 1.4, 1.7]

export function VoiceSettings({ helpers, changes }: { helpers: ReturnType<typeof useHelpers>; changes: number }) {
  const [voice, setVoice] = useState<Voice | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const playing = useSpeaking() === 'sample'
  const load = useCallback(() => void api.voice().then(setVoice, (e) => setFailure(codeOf(e))), [])
  useEffect(load, [load, changes])
  const save = (next: { voice?: string; speed?: number }) => {
    setFailure(null)
    stopSpeaking()
    api.setVoice({ voice: voice!.voice, speed: voice!.speed, ...next }).then(setVoice, (e) => setFailure(codeOf(e)))
  }
  const sample = () => {
    setFailure(null)
    playAll('sample', (n, signal) => (n === 0 ? api.sampleVoice(signal) : Promise.resolve(null))).catch((e) => setFailure(codeOf(e)))
  }
  if (!voice) return failure && <p className="warning" role="alert">{errorText(failure)}</p>
  return (
    <section>
      <h2>{t('voice.title')}</h2>
      {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
      <p>{t(voice.ready ? 'voice.on' : 'voice.off')}</p>
      <HelperList kinds={['voice-program', 'voice']} state={helpers} chosen={voice.voice} onChoose={(id: HelperId) => save({ voice: id })} onChanged={load} />
      {voice.ready && (
        <div className="actions">
          <label>{t('voice.speed')}{' '}
            <select value={voice.speed} onChange={(e) => save({ speed: Number(e.target.value) })}>
              {speeds.map((s) => <option key={s} value={s}>{t('voice.times', { n: s.toLocaleString(locale) })}</option>)}
            </select>
          </label>
          <button type="button" className="quiet" onClick={playing ? stopSpeaking : sample}>{t(playing ? 'voice.stop' : 'voice.sample')}</button>
        </div>
      )}
    </section>
  )
}
