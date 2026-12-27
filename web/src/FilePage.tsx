import { useEffect, useState } from 'react'
import { api, codeOf, type FileInfo, type FilePart } from './api'
import { follow } from './hooks'
import { errorText, t } from './i18n'

/** Çalışma setinden gelen adres, bölümü ve içindeki alıntıyı söyler. */
function target() {
  const [, part, quote] = /^#part-(\d+)\?(.+)$/.exec(location.hash) ?? []
  try {
    return part && quote ? { part: Number(part), quote: decodeURIComponent(quote) } : null
  } catch {
    return null
  }
}

function Marked({ text, quote }: { text: string; quote: string }) {
  const at = text.indexOf(quote)
  if (at < 0) return <p>{text}</p>
  return <p>{text.slice(0, at)}<mark ref={(el) => el?.scrollIntoView?.({ block: 'center' })}>{quote}</mark>{text.slice(at + quote.length)}</p>
}

/** Asistanın dosyadan okuduğu metni, yer adlarıyla gösterir. */
export function FilePage({ id, canStudy }: { id: string; canStudy: boolean }) {
  const [goal] = useState(target)
  const [data, setData] = useState<{ file: FileInfo; parts: FilePart[] } | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  useEffect(() => {
    let current = true
    setData(null)
    setFailure(null)
    api.file(id).then((d) => current && setData(d), (e: unknown) => current && setFailure(codeOf(e)))
    return () => { current = false }
  }, [id])
  return (
    <main className="page">
      <div className="column">
        {failure && <p className="warning" role="alert">{failure === 'not_found' ? t('file.missing') : errorText(failure)}</p>}
        {data && (
          <>
            <h1>{data.file.name}</h1>
            <p className="lead">{t('file.lead')}</p>
            {canStudy && <p><a className="quiet" href={`/study/note/${id}`} onClick={follow}>{t('study.fromFile')}</a></p>}
            {data.parts.map((p, i) => (
              <section key={i} id={`part-${i}`} className="part">
                <h2>{p.label}</h2>
                {goal?.part === i ? <Marked text={p.text} quote={goal.quote} /> : <p>{p.text}</p>}
              </section>
            ))}
          </>
        )}
      </div>
    </main>
  )
}
