import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { api, codeOf, type Collection, type Item, type Model } from './api'
import { follow } from './hooks'
import { errorText, t } from './i18n'
import { MAX_FILE_BYTES, toBase64 } from './image'

type Attempt = (action: () => Promise<unknown>) => Promise<boolean>

export function KnowledgePage({ local, models }: { local: boolean; models: Model[] | null }) {
  const [list, setList] = useState<Collection[] | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  const [adding, setAdding] = useState(false)
  const refresh = useCallback(async () => setList(await api.collections()), [])
  const attempt: Attempt = useCallback(async (action) => {
    setFailure(null)
    try {
      await action()
      await refresh()
      return true
    } catch (e) {
      setFailure(codeOf(e))
      return false
    }
  }, [refresh])
  useEffect(() => {
    void attempt(async () => undefined)
    // Dizinleme arkada sürer; sayılar sayfa açıkken güncellenir.
    const timer = setInterval(() => void refresh().catch(() => undefined), 5000)
    return () => clearInterval(timer)
  }, [attempt, refresh])
  const canEmbed = models?.some((m) => m.embedding)
  return (
    <main className="page">
      <div className="column">
        <h1>{t('knowledge.title')}</h1>
        <p className="lead">{t('knowledge.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        {models && !canEmbed && <p className="help">{t('knowledge.noEmbedding')} <a className="quiet" href="/models" onClick={follow}>{t('nav.models')}</a></p>}
        <ul className="devices">
          {list?.map((c) => <li key={c.id}><Pool named pool={c} canEmbed={canEmbed ?? false} attempt={attempt} /></li>)}
        </ul>
        {adding ? (
          <NewPool local={local} onCancel={() => setAdding(false)} onSave={async (name, folder) => { if (await attempt(() => api.addCollection(name, folder))) setAdding(false) }} />
        ) : (
          <button type="button" className="send" onClick={() => setAdding(true)}>{t('knowledge.new')}</button>
        )}
      </div>
    </main>
  )
}

function NewPool({ local, onSave, onCancel }: { local: boolean; onSave: (name: string, folder: string) => Promise<void>; onCancel: () => void }) {
  const [name, setName] = useState('')
  const [folder, setFolder] = useState('')
  const submit = (e: FormEvent) => {
    e.preventDefault()
    // "Yol olarak kopyala" yolu tırnak içinde verir.
    void onSave(name.trim(), folder.trim().replace(/^"(.*)"$/, '$1'))
  }
  return (
    <form className="fields" onSubmit={submit}>
      <label>{t('knowledge.name')}<input value={name} maxLength={60} autoFocus onChange={(e) => setName(e.target.value)} /></label>
      {local ? (
        <label>{t('knowledge.folder')}<input value={folder} placeholder={t('knowledge.folderHint')} onChange={(e) => setFolder(e.target.value)} /></label>
      ) : (
        <p className="help">{t('knowledge.folderLocal')}</p>
      )}
      <div className="buttons">
        <button type="submit" className="send" disabled={!name.trim()}>{t('knowledge.save')}</button>
        <button type="button" className="quiet" onClick={onCancel}>{t('models.keep')}</button>
      </div>
    </form>
  )
}

/** Havuzun durumu ve dosyaları. named değilse (proje havuzu) adı ve silme düğmesi görünmez. */
export function Pool({ named, pool: c, canEmbed, attempt }: { named?: boolean; pool: Collection; canEmbed: boolean; attempt: Attempt }) {
  const [items, setItems] = useState<Item[] | null>(null)
  const [asking, setAsking] = useState(false)
  const [adding, setAdding] = useState(false)
  const load = async () => setItems((await api.collection(c.id)).items)
  const upload = async (files: File[]) => {
    setAdding(true)
    for (const file of files) {
      if (!(await attempt(async () => { await api.addItem(c.id, file.name, await toBase64(file)) }))) break
    }
    if (items) await attempt(load)
    setAdding(false)
  }
  return (
    <div>
      <div className="row">
        {named && <h3>{c.name}</h3>}
        <span>{t('knowledge.count', { files: String(c.files), parts: String(c.parts) })}</span>
      </div>
      {c.folder && <p className="clamp">{c.folder}</p>}
      {c.errorCode && <p className="note failed">{errorText(c.errorCode)}</p>}
      {c.folder && !c.syncedAt && <p className="help">{t('knowledge.reading')}</p>}
      {canEmbed && c.embedded < c.parts && <p className="help">{t('knowledge.embedding', { done: String(c.embedded), total: String(c.parts) })}</p>}
      {c.failed > 0 && <p className="help">{t('knowledge.failed', { n: String(c.failed) })}</p>}
      {asking ? (
        <div className="confirm">
          <p>{t('knowledge.confirm')}</p>
          <button type="button" className="stop" onClick={() => void attempt(() => api.deleteCollection(c.id))}>{t('models.delete')}</button>
          <button type="button" className="quiet" onClick={() => setAsking(false)}>{t('models.keep')}</button>
        </div>
      ) : (
        <div className="actions">
          <button type="button" className="quiet" aria-expanded={items !== null} onClick={() => (items ? setItems(null) : void attempt(load))}>{t(items ? 'knowledge.hide' : 'knowledge.show')}</button>
          <label className="attach">
            {t(adding ? 'file.adding' : 'file.add')}
            <input type="file" multiple aria-label={t('file.add')} disabled={adding} onChange={(e) => {
              const files = [...(e.target.files ?? [])].filter((f) => f.size <= MAX_FILE_BYTES)
              e.target.value = ''
              void upload(files)
            }} />
          </label>
          {named && <button type="button" className="quiet danger" onClick={() => setAsking(true)}>{t('models.delete')}</button>}
        </div>
      )}
      {items && (
        <ul className="items">
          {items.map((i) => (
            <li key={i.id}>
              {i.fileId ? <a href={`/files/${i.fileId}`} onClick={follow}>{i.path ?? i.name}</a> : <span>{i.path ?? i.name}</span>}
              {i.errorCode && <span className="note failed">{errorText(i.errorCode)}</span>}
              {!i.path && <button type="button" className="quiet danger" aria-label={t('file.remove', { name: i.name })} onClick={() => void attempt(async () => { await api.deleteItem(c.id, i.id); await load() })}>{t('knowledge.remove')}</button>}
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
