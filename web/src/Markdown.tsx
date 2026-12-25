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

function CodeBlock({ children }: { children?: ReactNode }) {
  const ref = useRef<HTMLPreElement>(null)
  return (
    <div className="code">
      <CopyButton label={t('code.copy')} text={() => ref.current?.textContent ?? ''} />
      <pre ref={ref} tabIndex={0}>{children}</pre>
    </div>
  )
}

/** Model çıktısı güvenilmezdir: ham HTML işlenmez, uzaktaki görsel yerine bağlantı gösterilir. */
export const Markdown = memo(function Markdown({ text, sources = 0, onSource }: { text: string; sources?: number; onSource?: (n: number) => void }) {
  const plugins = useMemo(() => [remarkGfm, remarkCitations(new Set(Array.from({ length: sources }, (_, i) => i + 1)))], [sources])
  return (
    <div className="prose">
      <ReactMarkdown
        remarkPlugins={plugins}
        rehypePlugins={[rehypeHighlight]}
        components={{
          pre: ({ children }) => <CodeBlock>{children}</CodeBlock>,
          a: ({ href, children }) => href?.startsWith('#source-') && onSource ? <button type="button" className="cite" aria-label={t('source.open', { n: href.slice(8) })} onClick={() => onSource(Number(href.slice(8)))}>{children}</button> : <a href={href} target="_blank" rel="noreferrer noopener">{children}</a>,
          img: ({ src, alt }) => <a href={typeof src === 'string' ? src : undefined} target="_blank" rel="noreferrer noopener">{alt || String(src)}</a>,
          table: ({ children }) => <div className="table"><table>{children}</table></div>,
        }}
      >
        {text}
      </ReactMarkdown>
    </div>
  )
})
