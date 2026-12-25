import { useEffect, useState, type FormEvent } from 'react'
import { api, codeOf, type WebSearch } from './api'
import { errorText, t } from './i18n'

const providers = [
  { id: '', name: 'web.none', help: 'web.noneHelp' },
  { id: 'tavily', name: 'web.tavily', help: 'web.tavilyHelp' },
  { id: 'searxng', name: 'web.searxng', help: 'web.searxngHelp' },
] as const

export function WebSearchPage() {
  const [saved, setSaved] = useState<WebSearch | null>(null)
  const [provider, setProvider] = useState('')
  const [url, setUrl] = useState('')
  const [key, setKey] = useState('')
  const [failure, setFailure] = useState<string | null>(null)
  const show = (s: WebSearch) => {
    setSaved(s)
    setProvider(s.provider)
    setUrl(s.url ?? '')
    setKey('')
  }
  useEffect(() => {
    api.webSearch().then(show, (e) => setFailure(codeOf(e)))
  }, [])
  const submit = (e: FormEvent) => {
    e.preventDefault()
    setFailure(null)
    api.saveWebSearch({ provider, ...(provider === 'searxng' && { url: url.trim() }), ...(provider === 'tavily' && key.trim() && { key: key.trim() }) }).then(show, (e) => setFailure(codeOf(e)))
  }
  const incomplete = (provider === 'tavily' && !key.trim() && !saved?.hasKey) || (provider === 'searxng' && !url.trim())
  return (
    <main className="page">
      <div className="column">
        <h1>{t('web.title')}</h1>
        <p className="lead">{t('web.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        {saved && (
          <>
            <p role="status">{t(saved.ready ? 'web.on' : 'web.off')}</p>
            <form className="fields" onSubmit={submit}>
              <fieldset className="choices">
                <legend>{t('web.provider')}</legend>
                {providers.map((p) => (
                  <label key={p.id}>
                    <input type="radio" name="provider" checked={provider === p.id} onChange={() => setProvider(p.id)} />
                    <span><strong>{t(p.name)}</strong> {t(p.help)}</span>
                  </label>
                ))}
              </fieldset>
              {provider === 'tavily' && <label>{t('web.key')}<input type="password" autoComplete="off" value={key} placeholder={saved.hasKey ? t('web.keySaved') : ''} onChange={(e) => setKey(e.target.value)} /></label>}
              {provider === 'searxng' && <label>{t('web.address')}<input type="url" value={url} placeholder="http://127.0.0.1:8080" onChange={(e) => setUrl(e.target.value)} /></label>}
              <div className="buttons"><button type="submit" className="send" disabled={incomplete}>{t('form.save')}</button></div>
            </form>
          </>
        )}
      </div>
    </main>
  )
}
