import { useEffect, useState, type MouseEvent } from 'react'
import { api, type Chat, type Folder, type Hit } from './api'
import { t } from './i18n'

interface Props {
  chats: Chat[]
  folders: Folder[]
  chatId: string | null
  go: (path: string) => (e: MouseEvent) => void
}

/** Sohbet listesi: sabitlenenler, klasörler, ötekiler. Arama yazılınca yerini sonuçlar alır. */
export function ChatList({ chats, folders, chatId, go }: Props) {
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
  const groups = [
    { id: 'pinned', name: t('nav.pinned'), chats: chats.filter((c) => c.pinned) },
    ...folders.map((f) => ({ ...f, chats: chats.filter((c) => !c.pinned && c.folderId === f.id) })),
  ].filter((g) => g.chats.length > 0)
  const rest = chats.filter((c) => !c.pinned && !(c.folderId && known.has(c.folderId)))
  return (
    <>
      <input type="search" className="search" aria-label={t('search.label')} placeholder={t('search.label')} value={query} onChange={(e) => setQuery(e.target.value)} />
      <div className="list">
        {hits ? (
          hits.length ? <ul>{hits.map((h) => link(h.chat, h.excerpt))}</ul> : <p className="none">{t('search.none')}</p>
        ) : chats.length === 0 ? (
          <p className="none">{t('nav.empty')}</p>
        ) : (
          <>
            {groups.map((g) => (
              <div key={g.id} role="group" aria-label={g.name}>
                <p className="heading">{g.name}</p>
                <ul>{g.chats.map((c) => link(c))}</ul>
              </div>
            ))}
            {groups.length > 0 && rest.length > 0 && <p className="heading">{t('nav.others')}</p>}
            <ul>{rest.map((c) => link(c))}</ul>
          </>
        )}
      </div>
    </>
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
