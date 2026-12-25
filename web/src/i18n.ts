import tr from './locales/tr.json'

export type Key = keyof typeof tr

export function t(key: Key, values: Record<string, string> = {}): string {
  return tr[key].replace(/\{(\w+)\}/g, (_, name: string) => values[name] ?? '')
}

export function errorText(code: string): string {
  const key = `error.${code}`
  return key in tr ? tr[key as Key] : tr['error.unknown']
}

const gigabytes = new Intl.NumberFormat('tr', { minimumFractionDigits: 1, maximumFractionDigits: 1 })
export const formatSize = (bytes: number) => `${gigabytes.format(bytes / 2 ** 30)} GB`
