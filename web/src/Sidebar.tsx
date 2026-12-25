import { useEffect, useState, type FormEvent, type MouseEvent, type ReactNode } from 'react'
import { api, type Chat, type Folder, type Hit } from './api'
import { t } from './i18n'

interface Props {
  chats: Chat[]
  folders: Folder[]
  chatId: string | null
  attempt: (action: () => Promise<unknown>) => Promise<boolean>
  onChanged: () => void
  go: (path: string) => (e: MouseEvent) => void
}

/** Sohbet listesi: sabitlenenler, klasörler, ötekiler. Arama yazılınca yerini sonuçlar alır. */
export function ChatList({ chats, folders, chatId, attempt, onChanged, go }: Props) {
  const [query, setQuery] = useState('')
  const hits = useSearch(query.trim(), chats)
  const link = (c: Chat, excerpt?: string) => (
    <li key={c.id}>
      <a href={`/chats/${c.id}`} aria-current={c.id === chatId ? 'page' : undefined} onClick={go(`/chats/${c.id}`)}>
        {c.title}
        {excerpt && <small>{excerpt}</small>}
        {!excerpt && c.tags.length > 0 && <small>{c.tags.join(', ')}</small>}
      </a>
    </li>
  )
  const known = new Set(folders.map((f) => f.id))
  const pinned = chats.filter((c) => c.pinned)
  const rest = chats.filter((c) => !c.pinned && !(c.folderId && known.has(c.folderId)))
  return (
    <>
      <input type="search" className="search" aria-label={t('search.label')} placeholder={t('search.label')} value={query} onChange={(e) => setQuery(e.target.value)} />
      <div className="list">
        {hits ? (
          hits.length ? <ul>{hits.map((h) => link(h.chat, h.excerpt))}</ul> : <p className="none">{t('search.none')}</p>
        ) : chats.length + folders.length === 0 ? (
          <p className="none">{t('nav.empty')}</p>
        ) : (
          <>
            {pinned.length > 0 && (
              <div role="group" aria-label={t('nav.pinned')}>
                <p className="heading">{t('nav.pinned')}</p>
                <ul>{pinned.map((c) => link(c))}</ul>
              </div>
            )}
            {folders.map((f) => (
              <FolderGroup key={f.id} folder={f} attempt={attempt} onChanged={onChanged}>
                {chats.filter((c) => !c.pinned && c.folderId === f.id).map((c) => link(c))}
              </FolderGroup>
            ))}
            {pinned.length + folders.length > 0 && rest.length > 0 && <p className="heading">{t('nav.others')}</p>}
            <ul>{rest.map((c) => link(c))}</ul>
          </>
        )}
      </div>
    </>
  )
}

function FolderGroup({ folder: f, attempt, onChanged, children }: { folder: Folder; children: ReactNode } & Pick<Props, 'attempt' | 'onChanged'>) {
  const [mode, setMode] = useState<'view' | 'edit' | 'delete'>('view')
  const [name, setName] = useState(f.name)
  const run = async (action: () => Promise<unknown>) => {
    if (await attempt(action)) {
      setMode('view')
      onChanged()
    }
  }
  const rename = (e: FormEvent) => {
    e.preventDefault()
    if (name.trim()) void run(() => api.renameFolder(f.id, name.trim()))
  }
  return (
    <div role="group" aria-label={f.name}>
      <p className="heading">
        {f.name}
        <button type="button" aria-expanded={mode !== 'view'} aria-label={t('folder.edit', { name: f.name })} onClick={() => { setName(f.name); setMode(mode === 'view' ? 'edit' : 'view') }}>{t(mode === 'view' ? 'form.edit' : 'models.keep')}</button>
      </p>
      {mode === 'edit' && (
        <form className="folder" onSubmit={rename}>
          <input className="search" aria-label={t('chat.folderName')} value={name} maxLength={60} autoFocus onChange={(e) => setName(e.target.value)} />
          <button type="submit" disabled={!name.trim()}>{t('form.save')}</button>
          <button type="button" onClick={() => setMode('delete')}>{t('folder.delete')}</button>
        </form>
      )}
      {mode === 'delete' && (
        <div className="folder">
          <p>{t('folder.confirm')}</p>
          <button type="button" onClick={() => void run(() => api.deleteFolder(f.id))}>{t('models.delete')}</button>
        </div>
      )}
      <ul>{children}</ul>
    </div>
  )
}

/** Yazma durunca arar; sohbetler değişince sonuç da yenilenir. */
function useSearch(query: string, chats: Chat[]): Hit[] | null {
  const [result, setResult] = useState<{ query: string; hits: Hit[] } | null>(null)
  useEffect(() => {
    if (!query) return setResult(null)
    let stale = false
    const timer = setTimeout(() => {
      api.search(query).then((hits) => !stale && setResult({ query, hits }), () => undefined)
    }, 200)
    return () => {
      stale = true
      clearTimeout(timer)
    }
  }, [query, chats])
  return query && result ? result.hits : null
}
