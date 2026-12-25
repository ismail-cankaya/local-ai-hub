import { useState, type FormEvent } from 'react'
import { api, type Chat, type Folder } from './api'
import { t } from './i18n'

const NEW = 'new'

interface Props {
  chat: Chat
  folders: Folder[]
  attempt: (action: () => Promise<unknown>) => Promise<boolean>
  onChanged: () => void
  onTrashed: () => void
}

export function ChatSettings({ chat, folders, attempt, onChanged, onTrashed }: Props) {
  const [open, setOpen] = useState(false)
  return (
    <div className="settings">
      <button type="button" className="quiet" aria-expanded={open} onClick={() => setOpen(!open)}>{t(open ? 'chat.closeSettings' : 'chat.settings')}</button>
      {open && <Form chat={chat} folders={folders} attempt={attempt} onTrashed={onTrashed} onSaved={() => { setOpen(false); onChanged() }} />}
    </div>
  )
}

function Form({ chat, folders, attempt, onSaved, onTrashed }: Omit<Props, 'onChanged'> & { onSaved: () => void }) {
  const [title, setTitle] = useState(chat.title)
  const [tags, setTags] = useState(chat.tags.join(', '))
  const [pinned, setPinned] = useState(chat.pinned)
  const [folder, setFolder] = useState(chat.folderId ?? '')
  const [folderName, setFolderName] = useState('')

  const save = async (e: FormEvent) => {
    e.preventDefault()
    const ok = await attempt(async () => {
      const folderId = folder !== NEW ? folder : folderName.trim() ? (await api.addFolder(folderName)).id : ''
      await api.updateChat(chat.id, { title: title.trim(), pinned, folderId, tags: tags.split(',').map((x) => x.trim()).filter(Boolean) })
    })
    if (ok) onSaved()
  }
  return (
    <form className="fields" onSubmit={save}>
      <label>{t('chat.name')}<input value={title} maxLength={60} onChange={(e) => setTitle(e.target.value)} /></label>
      <label>{t('chat.tags')}<input value={tags} placeholder={t('chat.tagsHint')} onChange={(e) => setTags(e.target.value)} /></label>
      <label>
        {t('chat.folder')}
        <select value={folder} onChange={(e) => setFolder(e.target.value)}>
          <option value="">{t('chat.noFolder')}</option>
          {folders.map((f) => <option key={f.id} value={f.id}>{f.name}</option>)}
          <option value={NEW}>{t('chat.newFolder')}</option>
        </select>
      </label>
      {folder === NEW && <label>{t('chat.folderName')}<input value={folderName} maxLength={60} autoFocus onChange={(e) => setFolderName(e.target.value)} /></label>}
      <label className="check"><input type="checkbox" checked={pinned} onChange={(e) => setPinned(e.target.checked)} />{t('chat.pin')}</label>
      <div className="buttons">
        <button type="submit" className="send" disabled={!title.trim()}>{t('form.save')}</button>
        <a className="quiet" href={`/api/v1/chats/${chat.id}/export`} download>{t('chat.export')}</a>
        <button type="button" className="quiet danger" onClick={() => void attempt(async () => { await api.trashChat(chat.id); onTrashed() })}>{t('chat.trash')}</button>
      </div>
    </form>
  )
}
