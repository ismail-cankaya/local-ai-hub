import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { api, ApiError, codeOf, type Picture, type PictureSettings } from './api'
import { HelperList, useHelpers } from './Helpers'
import { errorText, t } from './i18n'
import { shrink } from './image'
import { PictureEditor } from './PictureEditor'

const shapes = {
  square: [1024, 1024],
  wide: [1216, 832],
  tall: [832, 1216],
  small: [768, 768],
} as const
type Shape = keyof typeof shapes

const label = (p: Picture) => p.prompt || t('edit.upscaled')
const pending = (p: Picture) => p.status === 'queued' || p.status === 'running'

/** Galeri; süren iş varken saniyede bir okunur. */
function usePictures() {
  const [models, setModels] = useState<string[] | null>(null)
  const [can, setCan] = useState({ edit: false, upscale: false })
  const [pictures, setPictures] = useState<Picture[]>([])
  const [more, setMore] = useState(false)
  const paged = useRef(false) // eski sayfalar açıldı
  const active = pictures.some(pending)
  const load = useCallback(async () => {
    const page = await api.pictures()
    setModels(page.models)
    setCan({ edit: page.canEdit, upscale: page.canUpscale })
    // Açılmış eski sayfalar yerinde kalır.
    const oldest = page.pictures.at(-1)?.createdAt ?? 0
    setPictures((old) => [...page.pictures, ...(page.more ? old.filter((p) => p.createdAt < oldest) : [])])
    if (!paged.current) setMore(page.more)
  }, [])
  useEffect(() => {
    void load().catch(() => undefined)
    if (!active) return
    const timer = setInterval(() => void load().catch(() => undefined), 1000)
    return () => clearInterval(timer)
  }, [active, load])
  const loadMore = async () => {
    const page = await api.pictures(pictures.at(-1)?.createdAt)
    paged.current = true
    setPictures((old) => [...old, ...page.pictures])
    setMore(page.more)
  }
  return { models, can, pictures, more, load, loadMore }
}

export function PicturesPage() {
  const { models, can, pictures, more, load, loadMore } = usePictures()
  const helpers = useHelpers(useCallback(() => void load().catch(() => undefined), [load]))
  const [failure, setFailure] = useState<string | null>(null)
  const [openId, setOpenId] = useState<string | null>(null)
  const [editing, setEditing] = useState<{ imageId: string; width: number; height: number; prompt?: string } | null>(null)
  const [settings, setSettings] = useState<PictureSettings>({ prompt: '', model: '', width: 1024, height: 1024, seed: 0 })
  const attempt = async (action: () => Promise<unknown>) => {
    setFailure(null)
    try {
      await action()
      await load()
      return true
    } catch (e) {
      setFailure(codeOf(e))
      return false
    }
  }
  const open = pictures.find((p) => p.id === openId && p.imageId)
  const ready = (models?.length ?? 0) > 0
  return (
    <main className="page">
      <div className="column wide">
        <h1>{t('pictures.title')}</h1>
        <p className="lead">{t('pictures.lead')}</p>
        {failure && <p className="warning" role="alert">{errorText(failure)}</p>}
        {editing ? (
          <PictureEditor
            source={editing}
            prompt={editing.prompt}
            onBack={() => setEditing(null)}
            onSubmit={async (edit) => { if (await attempt(() => api.startPicture(edit))) { setEditing(null); setOpenId(null) } }}
          />
        ) : open ? (
          <Detail
            key={open.id}
            picture={open}
            onEdit={can.edit ? () => setEditing({ imageId: open.imageId!, width: open.width, height: open.height }) : undefined}
            onUpscale={can.upscale && Math.max(open.width, open.height) <= 2048 ? async () => { if (await attempt(() => api.startPicture({ kind: 'upscale', source: open.imageId! }))) setOpenId(null) } : undefined}
            onBack={() => setOpenId(null)}
            onReuse={open.kind === 'upscale' ? undefined : () => { if (open.kind === 'edit') return setEditing({ imageId: open.sourceId!, width: open.width, height: open.height, prompt: open.prompt }); setSettings({ prompt: open.prompt, model: open.model, width: open.width, height: open.height, seed: open.seed }); setOpenId(null) }}
            onDelete={async () => { if (await attempt(() => api.deletePicture(open.id))) setOpenId(null) }}
          />
        ) : (
          <>
            {ready && <Form settings={settings} onSettings={setSettings} models={models!} onSubmit={() => attempt(() => api.startPicture(settings))} />}
            {can.edit && (
              <label className="upload quiet">{t('edit.upload')}
                <input type="file" accept="image/*" onChange={(e) => {
                  const file = e.target.files?.[0]
                  e.target.value = ''
                  if (file) void attempt(async () => {
                    const data = await shrink(file).catch(() => { throw new ApiError('bad_image') })
                    const image = await api.addImage(data)
                    setEditing({ imageId: image.id, width: image.width, height: image.height })
                  })
                }} />
              </label>
            )}
            {pictures.length > 0 && (
              <ul className="gallery" aria-label={t('pictures.gallery')}>
                {pictures.map((p) => (
                  <li key={p.id}>
                    {p.imageId ? (
                      <button type="button" className="picture" aria-label={t('pictures.open', { prompt: label(p) })} onClick={() => setOpenId(p.id)}>
                        <img src={`/api/v1/images/${p.imageId}/thumbnail`} alt="" width={p.width} height={p.height} loading="lazy" />
                      </button>
                    ) : (
                      <Waiting picture={p} ahead={pictures.filter((x) => pending(x) && x.createdAt < p.createdAt).length} attempt={attempt} />
                    )}
                    <p title={label(p)}>{label(p)}</p>
                  </li>
                ))}
              </ul>
            )}
            {more && <button type="button" className="quiet" onClick={() => void attempt(loadMore)}>{t('pictures.more')}</button>}
            <section>
              <h2>{t('pictures.setup')}</h2>
              <p>{t(ready ? 'pictures.on' : 'pictures.off')}</p>
              <HelperList kinds={['image-program', 'image-model', 'image-upscaler']} state={helpers} onChanged={() => void load().catch(() => undefined)} />
            </section>
          </>
        )}
      </div>
    </main>
  )
}

function Form({ settings, onSettings, models, onSubmit }: { settings: PictureSettings; onSettings: (s: PictureSettings) => void; models: string[]; onSubmit: () => Promise<unknown> }) {
  const [busy, setBusy] = useState(false)
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    await onSubmit()
    setBusy(false)
  }
  const shape = (Object.keys(shapes) as Shape[]).find((s) => shapes[s][0] === settings.width && shapes[s][1] === settings.height)
  return (
    <form className="fields" onSubmit={submit}>
      <label>{t('pictures.prompt')}
        <textarea rows={3} maxLength={4000} value={settings.prompt} placeholder={t('pictures.example')} onChange={(e) => onSettings({ ...settings, prompt: e.target.value })} />
      </label>
      <div className="picture-settings">
        <label>{t('pictures.shape')}
          <select value={shape ?? ''} onChange={(e) => { const [width, height] = shapes[e.target.value as Shape]; onSettings({ ...settings, width, height }) }}>
            {!shape && <option value="">{settings.width} × {settings.height}</option>}
            {(Object.keys(shapes) as Shape[]).map((s) => <option key={s} value={s}>{t(`pictures.${s}`)}</option>)}
          </select>
        </label>
        {models.length > 1 && (
          <label>{t('composer.model')}
            <select value={settings.model || models[0]} onChange={(e) => onSettings({ ...settings, model: e.target.value })}>
              {models.map((m) => <option key={m} value={m}>{t(`helper.${m as 'z-image'}`)}</option>)}
            </select>
          </label>
        )}
        <label>{t('pictures.seed')}
          <input inputMode="numeric" value={settings.seed || ''} placeholder={t('pictures.random')} onChange={(e) => onSettings({ ...settings, seed: Math.min(2 ** 31 - 1, Number(e.target.value.replace(/\D/g, ''))) })} />
        </label>
      </div>
      <p className="help">{t('pictures.seed.help')}</p>
      <div className="actions"><button type="submit" className="send" disabled={busy || !settings.prompt.trim()}>{t('pictures.create')}</button></div>
    </form>
  )
}

function Waiting({ picture: p, ahead, attempt }: { picture: Picture; ahead: number; attempt: (action: () => Promise<unknown>) => Promise<boolean> }) {
  if (!pending(p)) {
    return (
      <div className="picture blank">
        <span>{p.status === 'failed' ? errorText(p.errorCode ?? 'unknown') : t(p.status === 'cancelled' ? 'pictures.cancelled' : 'pictures.interrupted')}</span>
        <button type="button" className="quiet" onClick={() => void attempt(() => api.deletePicture(p.id))}>{t('pictures.dismiss')}</button>
      </div>
    )
  }
  return (
    <div className="picture blank" role="status">
      <span>{p.status === 'queued' ? (ahead ? t('pictures.queued', { n: ahead }) : t('pictures.next')) : p.step ? t('pictures.step', { step: p.step, steps: p.steps! }) : t('pictures.loading')}</span>
      {p.status === 'running' && <progress aria-label={t('pictures.progress')} value={p.step ? p.step / p.steps! : undefined} />}
      <button type="button" className="quiet" onClick={() => void attempt(() => api.cancelPicture(p.id))}>{t('pictures.stop')}</button>
    </div>
  )
}

function Detail({ picture: p, onBack, onReuse, onEdit, onUpscale, onDelete }: { picture: Picture; onBack: () => void; onReuse?: () => void; onEdit?: () => void; onUpscale?: () => void; onDelete: () => void }) {
  const [original, setOriginal] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const src = `/api/v1/images/${p.imageId}`
  return (
    <article className="picture-detail">
      <button type="button" className="quiet" onClick={onBack}>{t('pictures.back')}</button>
      <img src={original ? `/api/v1/images/${p.sourceId}` : src} alt={original ? t('edit.source') : label(p)} width={p.width} height={p.height} />
      <p>{label(p)}</p>
      <p className="fit">{t(p.kind === 'upscale' ? 'edit.made' : 'pictures.made', { model: t(`helper.${p.model as 'z-image'}`), width: p.width, height: p.height, seed: p.seed, seconds: Math.round((p.durationMs ?? 0) / 1000) })}</p>
      <div className="actions">
        {onEdit && <button type="button" className="send" onClick={onEdit}>{t('edit.open')}</button>}
        {p.sourceId && <button type="button" className="quiet" aria-pressed={original} onClick={() => setOriginal(!original)}>{t(original ? 'edit.showResult' : 'edit.showSource')}</button>}
        {onUpscale && <button type="button" className="quiet" onClick={onUpscale}>{t('edit.upscale')}</button>}
        {onReuse && <button type="button" className="quiet" onClick={onReuse}>{t('pictures.reuse')}</button>}
        <a className="quiet" href={src} download={`${p.id}.png`}>{t('pictures.save')}</a>
        {confirming ? (
          <>
            <span>{t('pictures.confirm')}</span>
            <button type="button" className="quiet danger" onClick={onDelete}>{t('models.delete')}</button>
            <button type="button" className="quiet" onClick={() => setConfirming(false)}>{t('models.keep')}</button>
          </>
        ) : (
          <button type="button" className="quiet danger" onClick={() => setConfirming(true)}>{t('pictures.delete')}</button>
        )}
      </div>
    </article>
  )
}
