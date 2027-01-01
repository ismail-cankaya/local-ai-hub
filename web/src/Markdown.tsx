import { memo, useMemo, useRef, useState, type ReactNode } from 'react'
import ReactMarkdown from 'react-markdown'
import rehypeHighlight from 'rehype-highlight'
import remarkGfm from 'remark-gfm'
import { remarkCitations } from './citations'
import { t } from './i18n'

export function CopyButton({ label, text }: { label: string; text: () => string }) {
  const [copied, setCopied] = useState(false)
  const copy = async () => {
    await navigator.clipboard.writeText(text())
    setCopied(true)
    setTimeout(() => setCopied(false), 1500)
  }
  return (
    <button type="button" className="quiet" onClick={() => void copy()}>
      {copied ? t('answer.copied') : label}
    </button>
  )
}

/** Metni çalışma panelinde açar. */
export type OpenArtifact = (content: string, language: string) => void

function CodeBlock({ children, onOpen }: { children?: ReactNode; onOpen?: OpenArtifact }) {
  const ref = useRef<HTMLPreElement>(null)
  return (
    <div className="code">
      <div className="bar">
      <CopyButton label={t('code.copy')} text={() => ref.current?.textContent ?? ''} />
      {onOpen && <button type="button" className="quiet" onClick={() => onOpen((ref.current?.textContent ?? '').replace(/\n$/, ''), /language-([\w+#.-]+)/.exec(ref.current?.firstElementChild?.className ?? '')?.[1] ?? 'text')}>{t('artifact.open')}</button>}
      </div>
      <pre ref={ref} tabIndex={0}>{children}</pre>
    </div>
  )
}

/** Model çıktısı güvenilmezdir: ham HTML işlenmez, uzaktaki görsel yerine bağlantı gösterilir, kullanıcının buradaki görseli görünür. */
export const Markdown = memo(function Markdown({ text, sources = 0, onSource, onOpen }: { text: string; sources?: number; onOpen?: OpenArtifact; onSource?: (n: number) => void }) {
  const plugins = useMemo(() => [remarkGfm, remarkCitations(new Set(Array.from({ length: sources }, (_, i) => i + 1)))], [sources])
  return (
    <div className="prose">
      <ReactMarkdown
        remarkPlugins={plugins}
        rehypePlugins={[rehypeHighlight]}
        components={{
          pre: ({ children }) => <CodeBlock onOpen={onOpen}>{children}</CodeBlock>,
          a: ({ href, children }) => href?.startsWith('#source-') && onSource ? <button type="button" className="cite" aria-label={t('source.open', { n: href.slice(8) })} onClick={() => onSource(Number(href.slice(8)))}>{children}</button> : <a href={href} target="_blank" rel="noreferrer noopener">{children}</a>,
          img: ({ src, alt }) => typeof src === 'string' && /^\/api\/v1\/images\/\w+$/.test(src) ? <img src={src} alt={alt ?? ''} loading="lazy" /> : <a href={typeof src === 'string' ? src : undefined} target="_blank" rel="noreferrer noopener">{alt || String(src)}</a>,
          table: ({ children }) => <div className="table"><table>{children}</table></div>,
        }}
      >
        {text}
      </ReactMarkdown>
    </div>
  )
})
