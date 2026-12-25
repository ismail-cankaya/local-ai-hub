import { useEffect, useState } from 'react'
import { api, codeOf, type FileInfo, type FilePart } from './api'
import { errorText, t } from './i18n'

/** Asistanın dosyadan okuduğu metni, yer adlarıyla gösterir. */
export function FilePage({ id }: { id: string }) {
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
            {data.parts.map((p, i) => (
              <section key={i} id={`part-${i}`} className="part">
                <h2>{p.label}</h2>
                <p>{p.text}</p>
              </section>
            ))}
          </>
        )}
      </div>
    </main>
  )
}
