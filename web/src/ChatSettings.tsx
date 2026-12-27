import { useState, type FormEvent } from 'react'
import { api, downloadFile, type Chat, type Collection, type Folder, type Project } from './api'
import { t } from './i18n'
import { ShareControls } from './Share'

const NEW = 'new'

interface Props {
  chat: Chat
  folders: Folder[]
  collections: Collection[]
  projects: Project[]
  canShare: boolean
  attempt: (action: () => Promise<unknown>) => Promise<boolean>
  onChanged: () => void
  onTrashed: () => void
}

export function ChatSettings({ chat, folders, collections, projects, canShare, attempt, onChanged, onTrashed }: Props) {
  const [open, setOpen] = useState(false)
  return (
    <div className="settings">
      <button type="button" className="quiet" aria-expanded={open} onClick={() => setOpen(!open)}>{t(open ? 'chat.closeSettings' : 'chat.settings')}</button>
      {open && <Form chat={chat} folders={folders} collections={collections} projects={projects} attempt={attempt} onTrashed={onTrashed} onSaved={() => { setOpen(false); onChanged() }} />}
      {open && canShare && <ShareControls chatId={chat.id} attempt={attempt} />}
    </div>
  )
}

function Form({ chat, folders, collections, projects, attempt, onSaved, onTrashed }: Omit<Props, 'onChanged' | 'canShare'> & { onSaved: () => void }) {
  const [title, setTitle] = useState(chat.title)
  const [tags, setTags] = useState(chat.tags.join(', '))
  const [pinned, setPinned] = useState(chat.pinned)
  const [folder, setFolder] = useState(chat.folderId ?? '')
  const [collection, setCollection] = useState(chat.collectionId ?? '')
  const [project, setProject] = useState(chat.projectId ?? '')
  const [folderName, setFolderName] = useState('')

  const save = async (e: FormEvent) => {
    e.preventDefault()
    const ok = await attempt(async () => {
      const folderId = folder !== NEW ? folder : folderName.trim() ? (await api.addFolder(folderName)).id : ''
      await api.updateChat(chat.id, { title: title.trim(), pinned, folderId, ...(collection !== (chat.collectionId ?? '') && { collectionId: collection }), ...(project !== (chat.projectId ?? '') && { projectId: project }), tags: tags.split(',').map((x) => x.trim()).filter(Boolean) })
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
      {projects.length > 0 && (
        <label>
          {t('composer.project')}
          <select value={project} onChange={(e) => setProject(e.target.value)}>
            <option value="">{t('composer.noProject')}</option>
            {projects.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
        </label>
      )}
      {collections.length > 0 && (
        <label>
          {t('composer.collection')}
          <select value={collection} onChange={(e) => setCollection(e.target.value)}>
            <option value="">{t('composer.noCollection')}</option>
            {collections.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
          </select>
        </label>
      )}
      <label className="check"><input type="checkbox" checked={pinned} onChange={(e) => setPinned(e.target.checked)} />{t('chat.pin')}</label>
      <div className="buttons">
        <button type="submit" className="send" disabled={!title.trim()}>{t('form.save')}</button>
        <a className="quiet" href={`/api/v1/chats/${chat.id}/export`} download>{t('chat.export')}</a>
        {(['docx', 'pdf'] as const).map((f) => <button key={f} type="button" className="quiet" onClick={() => void attempt(() => downloadFile(`/chats/${chat.id}/export?format=${f}`))}>{t(`export.${f}`)}</button>)}
        <button type="button" className="quiet danger" onClick={() => void attempt(async () => { await api.trashChat(chat.id); onTrashed() })}>{t('chat.trash')}</button>
      </div>
    </form>
  )
}
