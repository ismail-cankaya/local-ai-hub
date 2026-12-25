import { useState } from 'react'
import { api, codeOf, type CallFile, type Decision, type ToolCall } from './api'
import { errorText, formatSize, t, textOr } from './i18n'

export const toolName = (name: string) => textOr(`tool.${name}`, name.replace('__', ': '))

/** Girdinin okunur hali: tek alan varsa yalnızca değeri, çoksa "ad: değer" satırları. */
export function describeArguments(args: Record<string, unknown>): string {
  const show = (v: unknown) => (typeof v === 'string' ? v : JSON.stringify(v))
  const all = Object.entries(args)
  return all.length === 1 ? show(all[0]![1]) : all.map(([k, v]) => `${k}: ${show(v)}`).join('\n')
}

/** Cevap yazılırken çağrılan araçlar; onay bekleyen çağrı düğmeleriyle görünür. */
export function Calls({ calls, runId }: { calls: ToolCall[]; runId?: string }) {
  return (
    <ul className="calls" aria-label={t('calls.title')}>
      {calls.map((c) => <li key={c.id}>{c.status === 'waiting' && runId ? <Approval call={c} runId={runId} /> : <><Entry call={c} /><Made files={c.files} /></>}</li>)}
    </ul>
  )
}

/** Aracın ürettiği dosyalar: resimler görünür, ötekiler indirilir. */
function Made({ files }: { files?: CallFile[] }) {
  if (!files?.length) return null
  const address = (f: CallFile) => `/api/v1/call-files/${f.id}`
  return (
    <div className="made">
      {files.filter((f) => f.mime.startsWith('image/')).map((f) => <a key={f.id} href={address(f)} target="_blank" rel="noreferrer"><img src={address(f)} alt={f.name} /></a>)}
      {files.map((f) => <a key={f.id} href={address(f)} download={f.name}>{t('calls.download', { name: f.name, size: formatSize(f.size) })}</a>)}
    </div>
  )
}

export function Entry({ call: c }: { call: ToolCall }) {
  const input = describeArguments(c.arguments)
  return (
    <details className={c.status === 'failed' || c.status === 'denied' ? 'off' : undefined}>
      <summary><strong>{toolName(c.name)}</strong> <span>{input.replace(/\s+/g, ' ')}</span> <em>{t(`calls.${c.status}`)}</em></summary>
      {input && <pre>{input}</pre>}
      {c.result && <pre className="result">{c.result}</pre>}
    </details>
  )
}

function Approval({ call: c, runId }: { call: ToolCall; runId: string }) {
  const [busy, setBusy] = useState(false)
  const [failure, setFailure] = useState<string | null>(null)
  const decide = async (decision: Decision) => {
    setBusy(true)
    setFailure(null)
    try {
      await api.decide(runId, c.id, decision)
    } catch (e) {
      setFailure(codeOf(e))
      setBusy(false)
    }
  }
  const input = describeArguments(c.arguments)
  return (
    <section className="approval" role="group" aria-label={t('approval.title', { tool: toolName(c.name) })}>
      <h3>{t('approval.title', { tool: toolName(c.name) })}</h3>
      <p>{t(`level.${c.level}`)}</p>
      {input && <pre>{input}</pre>}
      {c.level === 'network' && !c.canRemember && <p className="note">{t('approval.private')}</p>}
      {failure && <p className="note failed" role="alert">{errorText(failure)}</p>}
      <div className="buttons">
        <button type="button" className="send" disabled={busy} onClick={() => void decide('once')}>{t('approval.once')}</button>
        {c.canRemember && <button type="button" className="quiet" disabled={busy} onClick={() => void decide('chat')}>{t('approval.chat')}</button>}
        <button type="button" className="quiet" disabled={busy} onClick={() => void decide('deny')}>{t('approval.deny')}</button>
      </div>
    </section>
  )
}
