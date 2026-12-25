import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, codeOf, type Device, type Pairing, type Remote } from './api'
import { navigate } from './hooks'
import { errorText, t } from './i18n'

const time = new Intl.DateTimeFormat('tr', { dateStyle: 'medium', timeStyle: 'short' })

export function DevicesPage() {
  const [remote, setRemote] = useState<Remote | null>(null)
  const [devices, setDevices] = useState<Device[]>([])
  const [pairing, setPairing] = useState<Pairing | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const [test, setTest] = useState<'running' | 'ok' | null>(null)

  const attempt = useCallback(async (action: () => Promise<void>) => {
    setFailure(null)
    try {
      await action()
    } catch (e) {
      setFailure(codeOf(e))
    }
  }, [])
  const load = useCallback(() => attempt(async () => {
    setRemote(await api.remote())
    setDevices(await api.devices())
  }), [attempt])
  useEffect(() => void load(), [load])

  // Kod ekrandayken yeni eşleşen cihaz listeye düşer ve kod kapanır.
  const count = devices.length
  useEffect(() => {
    if (!pairing) return
    const timer = setInterval(() => {
      if (Date.now() > pairing.expiresAt) setPairing(null)
      void api.devices().then((list) => {
        setDevices(list)
        if (list.length > count) setPairing(null)
      }, () => undefined)
    }, 2000)
    return () => clearInterval(timer)
  }, [pairing, count])

  const runTest = () => attempt(async () => {
    setTest('running')
    try {
      await api.testRemote()
      setTest('ok')
    } catch (e) {
      setTest(null)
      throw e
    }
  })

  return (
    <main className="page">
      <div className="column">
        <h1>{t('devices.title')}</h1>
        <p className="lead">{t('devices.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        {remote?.host && (
          <>
            {devices.length ? (
              <ul className="devices">
                {devices.map((d) => <DeviceRow key={d.id} device={d} onRevoke={() => attempt(async () => setDevices(await api.revoke(d.id)))} />)}
              </ul>
            ) : <p>{t('devices.none')}</p>}
            {pairing ? (
              <div className="pairing">
                <svg viewBox={`0 0 ${pairing.qr.size} ${pairing.qr.size}`} role="img" aria-label={t('devices.qr')} shapeRendering="crispEdges"><path d={pairing.qr.path} fill="#000" /></svg>
                <div>
                  <p className="pin">{`${pairing.code.slice(0, 3)} ${pairing.code.slice(3)}`}</p>
                  <p>{t('devices.scan', { url: `https://${remote.host}` })}</p>
                  <p className="help">{t('devices.expires')}</p>
                </div>
              </div>
            ) : (
              <button type="button" className="send" onClick={() => attempt(async () => setPairing(await api.startPairing()))}>{t('devices.add')}</button>
            )}
          </>
        )}
        <h2>{t('remote.title')}</h2>
        {remote && <RemoteSetup remote={remote} />}
        {remote && (
          <div className="buttons">
            {remote.host ? (
              <>
                <button type="button" className="release" disabled={test === 'running'} onClick={runTest}>{t(test === 'running' ? 'remote.testing' : 'remote.test')}</button>
                <button type="button" className="quiet" onClick={() => attempt(async () => { setRemote(await api.setRemote('')); setPairing(null); setTest(null) })}>{t('remote.disable')}</button>
              </>
            ) : ready(remote) && (
              <button type="button" className="send" onClick={() => attempt(async () => setRemote(await api.setRemote(remote.tailscale.host)))}>{t('remote.enable')}</button>
            )}
            <button type="button" className="quiet" onClick={() => void load()}>{t('remote.recheck')}</button>
            {test === 'ok' && <span role="status">{t('remote.testOk')}</span>}
          </div>
        )}
      </div>
    </main>
  )
}

const ready = ({ tailscale: s }: Remote) => s.installed && s.running && s.https && s.serving

function RemoteSetup({ remote }: { remote: Remote }) {
  const s = remote.tailscale
  const step = !s.installed ? 'remote.install' : !s.running ? 'remote.start' : !s.https ? 'remote.https' : !s.serving ? 'remote.serve' : null
  return (
    <>
      {remote.host && <p>{t('remote.on', { host: remote.host })}</p>}
      {s.funnel && <p className="warning" role="alert">{t('remote.funnel')}</p>}
      {step && <p>{t(step)}</p>}
      {step === 'remote.serve' && <p className="command">{`tailscale serve --bg ${remote.port}`}</p>}
    </>
  )
}

function DeviceRow({ device: d, onRevoke }: { device: Device; onRevoke: () => void }) {
  const [asking, setAsking] = useState(false)
  return (
    <li>
      <div className="row"><h3>{d.name}</h3><span>{t('devices.seen', { time: time.format(d.lastSeenAt) })}</span></div>
      {asking ? (
        <div className="confirm">
          <p>{t('devices.revokeConfirm')}</p>
          <button type="button" className="stop" onClick={onRevoke}>{t('devices.revokeNow')}</button>
          <button type="button" className="quiet" onClick={() => setAsking(false)}>{t('models.keep')}</button>
        </div>
      ) : (
        <div className="actions"><button type="button" className="quiet" onClick={() => setAsking(true)}>{t('devices.revoke')}</button></div>
      )}
    </li>
  )
}

export function PairPage({ onPaired }: { onPaired: () => void }) {
  const [code, setCode] = useState(() => /^#(\d{6})$/.exec(location.hash)?.[1] ?? '')
  const [name, setName] = useState(t('pair.defaultName'))
  const [failure, setFailure] = useState<string | null>(null)
  // Kod adres çubuğunda ve geçmişte kalmasın.
  useEffect(() => history.replaceState(null, '', location.pathname), [])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setFailure(null)
    try {
      await api.claim(code.replace(/\s/g, ''), name)
      navigate('/')
      onPaired()
    } catch (err) {
      setFailure(codeOf(err))
    }
  }
  return (
    <main className="pair">
      <h1>{t('pair.title')}</h1>
      <p>{t('pair.body')}</p>
      <form onSubmit={submit}>
        <label>{t('pair.code')}<input value={code} inputMode="numeric" autoComplete="one-time-code" maxLength={7} onChange={(e) => setCode(e.target.value)} /></label>
        <label>{t('pair.name')}<input value={name} maxLength={60} onChange={(e) => setName(e.target.value)} /></label>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        <button type="submit" className="send" disabled={code.replace(/\s/g, '').length !== 6}>{t('pair.submit')}</button>
      </form>
    </main>
  )
}
