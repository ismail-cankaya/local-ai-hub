import { useCallback, useEffect, useState } from 'react'
import { api, codeOf, type ToolCall, type ToolInfo } from './api'
import { Entry, toolName } from './Calls'
import { HelperList, useHelpers } from './Helpers'
import { follow } from './hooks'
import { errorText, locale, t, textOr } from './i18n'

const nothing = () => {}

/** Hangi araçların açık olduğu ve bugüne kadarki çağrıların kaydı. */
export function ToolsPage({ local }: { local: boolean }) {
  const [tools, setTools] = useState<ToolInfo[]>([])
  const [log, setLog] = useState<{ calls: ToolCall[]; more: boolean }>({ calls: [], more: false })
  const helpers = useHelpers(nothing)
  const [failure, setFailure] = useState<string | null>(null)
  const run = useCallback(async (action: () => Promise<void>) => {
    setFailure(null)
    try {
      await action()
    } catch (e) {
      setFailure(codeOf(e))
    }
  }, [])
  useEffect(() => {
    void run(async () => {
      setTools((await api.tools()).tools)
      setLog(await api.toolCalls())
    })
  }, [run])
  return (
    <main className="page">
      <div className="column">
        <h1>{t('tools.title')}</h1>
        <p className="lead">{t('tools.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        <ul className="devices">
          {tools.map((x) => (
            <li key={x.name}>
              <label className="toggle"><input type="checkbox" checked={x.enabled} disabled={!local} onChange={(e) => void run(async () => setTools((await api.setTool(x.name, e.target.checked)).tools))} />{toolName(x.name)}</label>
              <p className="help">{textOr(`tool.${x.name}.about`, '')} {t(`level.${x.level}.rule`)}</p>
            </li>
          ))}
        </ul>
        {!local && <p className="help">{t('tools.localOnly')}</p>}
        <h2>{t('tools.packages')}</h2>
        <HelperList kinds={['python-packages']} state={helpers} onChanged={nothing} />
        <h2>{t('tools.log')}</h2>
        {log.calls.length === 0 && <p className="help">{t('tools.logEmpty')}</p>}
        <ul className="calls">
          {log.calls.map((c) => (
            <li key={c.id}>
              <Entry call={c} />
              <p className="help">{new Date(c.createdAt).toLocaleString(locale)}{c.decision && ` ${t(`decision.${c.decision}`)}`} <a href={`/chats/${c.chatId}`} onClick={follow}>{t('tools.openChat')}</a></p>
            </li>
          ))}
        </ul>
        {log.more && <button type="button" className="quiet" onClick={() => void run(async () => { const next = await api.toolCalls(log.calls.at(-1)!.createdAt); setLog({ calls: [...log.calls, ...next.calls], more: next.more }) })}>{t('tools.more')}</button>}
      </div>
    </main>
  )
}
