interface Node {
  type: string
  value?: string
  url?: string
  children?: Node[]
}

/** Metindeki [1] ya da [1, 3] numaralarını, kaynağı varsa bağlantıya çevirir. Kod bloklarına dokunmaz. */
export function remarkCitations(known: Set<number>) {
  const split = (text: string): Node[] => {
    const out: Node[] = []
    let at = 0
    for (const m of text.matchAll(/\[(\d+(?:\s*,\s*\d+)*)\]/g)) {
      const numbers = m[1]!.split(',').map(Number)
      if (!numbers.every((n) => known.has(n))) continue
      if (m.index > at) out.push({ type: 'text', value: text.slice(at, m.index) })
      out.push(...numbers.map((n) => ({ type: 'link', url: `#source-${n}`, children: [{ type: 'text', value: String(n) }] })))
      at = m.index + m[0].length
    }
    if (at < text.length) out.push({ type: 'text', value: text.slice(at) })
    return out
  }
  const walk = (node: Node) => {
    if (!node.children || node.type === 'link') return
    node.children = node.children.flatMap((c) => (c.type === 'text' ? split(c.value ?? '') : [c]))
    node.children.forEach(walk)
  }
  return () => walk
}

/** Metinde anılan kaynak numaraları. */
export const cited = (text: string) => new Set([...text.replace(/```[\s\S]*?(```|$)|`[^`]*`/g, '').matchAll(/\[(\d+(?:\s*,\s*\d+)*)\]/g)].flatMap((m) => m[1]!.split(',').map(Number)))
