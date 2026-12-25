import { useCallback, useEffect, useState } from 'react'
import { api, codeOf, type BridgeState } from './api'
import { errorText, t } from './i18n'

/** remote-control ile eşleşme (ADR-0038). Sayıyı iki ekranda karşılaştırmak kullanıcının işidir. */
export function BridgeCard() {
  const [state, setState] = useState<BridgeState | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const [code, setCode] = useState('')
  const [port, setPort] = useState('47800')
  const [check, setCheck] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const run = useCallback(async (work: () => Promise<void>) => {
    setFailure(null)
    setBusy(true)
    try {
      await work()
    } catch (e) {
      setFailure(codeOf(e))
      setCheck(null)
    } finally {
      setBusy(false)
    }
  }, [])
  useEffect(() => void run(async () => setState(await api.bridge())), [run])
  if (!state && !failure) return null
  return (
    <section aria-label={t('bridge.title')}>
      <h2>{t('bridge.title')}</h2>
      <p className="help">{t('bridge.lead')}</p>
      {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
      {state?.paired ? (
        <>
          <p>{state.problem ? errorText(state.problem) : t('bridge.paired', { name: state.device ?? '' })}</p>
          <div className="actions"><button type="button" className="quiet danger" disabled={busy} onClick={() => void run(async () => setState(await api.forgetBridge()))}>{t('bridge.forget')}</button></div>
          <p className="help">{t('bridge.forgetHelp')}</p>
        </>
      ) : check ? (
        <div className="fields">
          <p>{t('bridge.compare')}</p>
          <pre className="command">{check}</pre>
          {busy && <p role="status" className="help">{t('bridge.waiting')}</p>}
          <div className="buttons">
            <button type="button" className="send" disabled={busy} onClick={() => void run(async () => { setState(await api.confirmBridge()); setCheck(null); setCode('') })}>{t('bridge.same')}</button>
            <button type="button" className="quiet" disabled={busy} onClick={() => void run(async () => { setState(await api.forgetBridge()); setCheck(null) })}>{t('bridge.different')}</button>
          </div>
        </div>
      ) : (
        <form className="fields" onSubmit={(e) => { e.preventDefault(); void run(async () => setCheck(await api.pairBridge(code.trim(), Number(port)))) }}>
          <p>{t('bridge.how')}</p>
          <label>{t('bridge.code')}<input value={code} inputMode="numeric" maxLength={6} autoComplete="off" onChange={(e) => setCode(e.target.value)} /></label>
          <label>{t('bridge.port')}<input type="number" min={1} max={65535} value={port} onChange={(e) => setPort(e.target.value)} /></label>
          <div className="buttons"><button type="submit" className="send" disabled={busy || code.trim().length !== 6}>{t('bridge.pair')}</button></div>
        </form>
      )}
    </section>
  )
}
